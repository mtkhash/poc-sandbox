// order は注文のサービス（指揮役）。自分の DB（orders）だけを持ち、在庫と決済は REST で呼ぶ。
// 1件の流れ: orders に pending（コミット）→ 在庫を確保 → 与信 → confirmed（コミット）
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"day079/internal/svc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type orderReq struct {
	SKU    string `json:"sku"`
	Qty    int    `json:"qty"`
	Amount int    `json:"amount"`
}

type server struct {
	db           *pgxpool.Pool
	client       *http.Client // 1つを使い回す（keep-alive で接続を再利用）
	inventoryURL string
	paymentURL   string

	// day79 ステップ4。どれも既定は無効（0・nil）で、ステップ1〜3と同じ動き
	timeout time.Duration // ORDER_TIMEOUT: 在庫・決済の呼び出しごとの上限
	retries int           // ORDER_RETRIES: 決済がタイムアウト・5xx の時に、同じ order_id で追加で呼ぶ回数
	breaker *breaker      // ORDER_BREAKER=N/期間: 決済が N 回続けて失敗したら、期間の間は呼ばずに断る

	inflight, inflightMax atomic.Int64 // 同時に処理中の注文の数と、その最大

	// day79 ステップ5。どれも既定は無効
	compensate       bool         // ORDER_COMPENSATE=1: 確保の後で失敗したら、在庫を戻し決済に取り消しを送る
	compOK, compFail atomic.Int64 // 補償の呼び出しの成功・失敗の数
	async            bool         // ORDER_MODE=async: outbox に書いて 202 を返し、裏の係が進める
}

// breaker は決済の呼び出しのサーキットブレーカー（day79 ステップ4）。
// 閉（呼ぶ）→ N 回続けて失敗で開（呼ばずに断る）→ 期間の後に1回だけ試す（半開）→ 成功で閉・失敗でまた開。
type breaker struct {
	mu       sync.Mutex
	limit    int
	open     time.Duration
	fails    int
	openedAt time.Time // 開いた時刻。ゼロなら閉
	probing  bool      // 半開で1回試している最中
}

// allow は呼んでよいか。開いている間は false。期間が過ぎたら最初の1回だけ true（半開の試し）。
func (b *breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.openedAt.IsZero() {
		return true
	}
	if time.Since(b.openedAt) < b.open || b.probing {
		return false
	}
	b.probing = true
	log.Printf("breaker half-open")
	return true
}

func (b *breaker) done(ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ok {
		if !b.openedAt.IsZero() {
			log.Printf("breaker closed")
		}
		b.fails, b.openedAt, b.probing = 0, time.Time{}, false
		return
	}
	b.fails++
	if b.probing || (b.openedAt.IsZero() && b.fails >= b.limit) {
		b.openedAt, b.probing = time.Now(), false
		log.Printf("breaker open (fails=%d)", b.fails)
	}
}

func parseBreaker(v string) *breaker {
	n, d, ok := strings.Cut(v, "/")
	if !ok {
		return nil
	}
	limit, err1 := strconv.Atoi(n)
	open, err2 := time.ParseDuration(d)
	if err1 != nil || err2 != nil {
		log.Fatalf("ORDER_BREAKER: %q", v)
	}
	return &breaker{limit: limit, open: open}
}

func main() {
	svc.SetupOTel(context.Background())
	// ORDER_PLAIN_CLIENT=1 で送り口だけ計装しない（traceparent を載せない。ステップ2の切れ方を見る用）
	tr := svc.Transport(&http.Transport{MaxIdleConnsPerHost: 64}, os.Getenv("ORDER_PLAIN_CLIENT") == "1")
	s := &server{
		db:           svc.Pool(context.Background()),
		client:       &http.Client{Transport: tr},
		inventoryURL: os.Getenv("INVENTORY_URL"),
		paymentURL:   os.Getenv("PAYMENT_URL"),
		breaker:      parseBreaker(os.Getenv("ORDER_BREAKER")),
	}
	s.timeout, _ = time.ParseDuration(os.Getenv("ORDER_TIMEOUT"))
	s.retries, _ = strconv.Atoi(os.Getenv("ORDER_RETRIES"))
	s.compensate = os.Getenv("ORDER_COMPENSATE") == "1"
	s.async = os.Getenv("ORDER_MODE") == "async"
	mux := http.NewServeMux()
	if s.async {
		s.startOutbox(context.Background()) // day79 ステップ5
		mux.HandleFunc("POST /orders", s.createAsync)
	} else {
		mux.HandleFunc("POST /orders", s.create)
	}
	mux.HandleFunc("GET /orders/{id}", s.get)
	mux.HandleFunc("GET /debug/compensate", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "{\"ok\":%d,\"fail\":%d}\n", s.compOK.Load(), s.compFail.Load())
	})
	mux.HandleFunc("POST /debug/reconcile", s.reconcile)
	// 同時に処理中の注文の数と最大。?reset=1 で最大を 0 に戻す（day79 ステップ4）
	mux.HandleFunc("GET /debug/inflight", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "{\"cur\":%d,\"max\":%d}\n", s.inflight.Load(), s.inflightMax.Load())
		if r.URL.Query().Get("reset") == "1" {
			s.inflightMax.Store(0)
		}
	})
	svc.Serve(svc.Handler(mux))
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	n := s.inflight.Add(1)
	defer s.inflight.Add(-1)
	for m := s.inflightMax.Load(); n > m && !s.inflightMax.CompareAndSwap(m, n); m = s.inflightMax.Load() {
	}
	ctx := r.Context()
	var req orderReq
	if err := svc.ReadJSON(r, &req); err != nil {
		svc.Error(w, 400, "bad json")
		return
	}
	id := uuid.New()
	var t svc.Timing
	var dbDur time.Duration

	t0 := time.Now()
	_, err := s.db.Exec(ctx, `INSERT INTO orders (id, sku, qty, amount, status) VALUES ($1, $2, $3, $4, 'pending')`, id, req.SKU, req.Qty, req.Amount)
	dbDur += time.Since(t0)
	if err != nil {
		svc.Error(w, 500, err.Error())
		return
	}

	status := "confirmed"
	code, invCall, invApp, err := s.call(ctx, s.inventoryURL+"/reservations", map[string]any{"order_id": id, "sku": req.SKU, "qty": req.Qty})
	t.Add("inv", invCall)
	t.Add("inv_app", invApp)
	reserved := err != nil || code == 201 // タイムアウトなどで分からない時も、確保された前提で戻す（day79 ステップ5）
	if err != nil || code != 201 {
		status = "failed"
	} else {
		var payCall, payApp time.Duration
		code, payCall, payApp, err = s.pay(ctx, id, req.Amount)
		t.Add("pay", payCall)
		t.Add("pay_app", payApp)
		if err != nil || code != 201 {
			status = "failed"
		}
	}
	// 補償（day79 ステップ5）: ROLLBACK の代わりに、先に済んだ分を戻してと頼む。どちらも同じ order_id で何度送ってもよい（冪等）
	if status == "failed" && reserved && s.compensate {
		s.compensateOrder(ctx, id)
	}

	t0 = time.Now()
	_, uerr := s.db.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1`, id, status)
	dbDur += time.Since(t0)
	t.Add("db", dbDur)
	t.Set(w)
	if uerr != nil {
		svc.Error(w, 500, uerr.Error())
		return
	}
	if status != "confirmed" {
		msg := fmt.Sprintf("status %d", code)
		if err != nil {
			msg = err.Error()
		}
		svc.WriteJSON(w, 502, map[string]any{"id": id, "status": status, "error": msg})
		return
	}
	svc.WriteJSON(w, 201, map[string]any{"id": id, "status": status})
}

// pay は決済を呼ぶ。ブレーカーが開いていれば呼ばずに断り、タイムアウト・5xx なら同じ order_id で retries 回まで呼び直す（day79 ステップ4）
func (s *server) pay(ctx context.Context, id uuid.UUID, amount int) (int, time.Duration, time.Duration, error) {
	start := time.Now()
	var code int
	var app time.Duration
	var err error
	for attempt := 0; attempt <= s.retries; attempt++ {
		if s.breaker != nil && !s.breaker.allow() {
			return 0, time.Since(start), 0, fmt.Errorf("breaker open")
		}
		code, _, app, err = s.call(ctx, s.paymentURL+"/authorizations", map[string]any{"order_id": id, "amount": amount})
		ok := err == nil && code < 500
		if s.breaker != nil {
			s.breaker.done(ok)
		}
		if ok || ctx.Err() != nil {
			break
		}
	}
	return code, time.Since(start), app, err
}

// call は JSON を POST し、状態コード・呼び出しの時間・相手の中の処理時間（Server-Timing の app）を返す。
func (s *server) call(ctx context.Context, url string, body any) (int, time.Duration, time.Duration, error) {
	b, _ := json.Marshal(body)
	start := time.Now()
	if s.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	if err != nil {
		return 0, 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, time.Since(start), 0, err
	}
	_, _ = io.Copy(io.Discard, resp.Body) // 読み切ると接続が使い回せる
	resp.Body.Close()
	return resp.StatusCode, time.Since(start), svc.AppDur(resp.Header), nil
}

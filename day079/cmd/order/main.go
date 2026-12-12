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

	ecv1 "day079/gen/ec/v1"
	"day079/gen/ec/v1/ecv1connect"
	"day079/internal/svc"

	"connectrpc.com/connect/v2"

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

	// day79 ステップ6。ORDER_RPC=grpc の時だけ使う（nil なら REST）。同期の流れの確保と与信だけを gRPC にする
	invRPC ecv1connect.InventoryServiceClient
	payRPC ecv1connect.PaymentServiceClient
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
	if os.Getenv("ORDER_RPC") == "grpc" {
		// day79 ステップ6: h2c の Transport を1つにして、在庫・決済それぞれへ1本の HTTP/2 の接続に要求を並べる
		h2 := svc.H2CTransport()
		s.invRPC = ecv1connect.NewInventoryServiceClient(svc.RPCClient(s.inventoryURL, h2))
		s.payRPC = ecv1connect.NewPaymentServiceClient(svc.RPCClient(s.paymentURL, h2))
		log.Printf("rpc: grpc (h2c)")
	}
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
	code, invCall, invApp, err := s.reserve(ctx, id, req.SKU, req.Qty)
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
		code, _, app, err = s.authorize(ctx, id, amount)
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

// reserve は在庫の確保を呼ぶ。REST か gRPC か（ORDER_RPC）を選び、どちらも REST の状態コードの形で返す（day79 ステップ6）
func (s *server) reserve(ctx context.Context, id uuid.UUID, sku string, qty int) (int, time.Duration, time.Duration, error) {
	if s.invRPC == nil {
		return s.call(ctx, s.inventoryURL+"/reservations", map[string]any{"order_id": id, "sku": sku, "qty": qty})
	}
	return s.rpc(ctx, func(ctx context.Context) error {
		_, err := s.invRPC.Reserve(ctx, &ecv1.ReserveRequest{OrderId: id.String(), Sku: sku, Qty: int32(qty)})
		return err
	})
}

// authorize は与信を呼ぶ。reserve と同じく REST か gRPC か（day79 ステップ6）
func (s *server) authorize(ctx context.Context, id uuid.UUID, amount int) (int, time.Duration, time.Duration, error) {
	if s.payRPC == nil {
		return s.call(ctx, s.paymentURL+"/authorizations", map[string]any{"order_id": id, "amount": amount})
	}
	return s.rpc(ctx, func(ctx context.Context) error {
		_, err := s.payRPC.Authorize(ctx, &ecv1.AuthorizeRequest{OrderId: id.String(), Amount: int32(amount)})
		return err
	})
}

// rpc は gRPC の1回の呼び出しを、call と同じ形（状態コード・呼び出しの時間・相手の中の時間）にする（day79 ステップ6）。
// gRPC の状態は REST の状態コードに写す。相手から答えが来なかった（期限切れ・つながらない）時は err を返す
func (s *server) rpc(ctx context.Context, do func(context.Context) error) (int, time.Duration, time.Duration, error) {
	start := time.Now()
	if s.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.timeout)
		defer cancel()
	}
	ctx, info := connect.NewClientContext(ctx)
	err := do(ctx)
	dur := time.Since(start)
	app := svc.RPCApp(info)
	if err == nil {
		return 201, dur, app, nil
	}
	switch connect.CodeOf(err) {
	case connect.CodeFailedPrecondition, connect.CodeAlreadyExists:
		return 409, dur, app, nil
	case connect.CodeInvalidArgument:
		return 400, dur, app, nil
	case connect.CodeInternal:
		return 500, dur, app, nil
	}
	return 0, dur, 0, err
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

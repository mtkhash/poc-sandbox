// order は注文のサービス（指揮役）。自分の DB（orders）だけを持ち、在庫と決済は REST で呼ぶ。
// 1件の流れ: orders に pending（コミット）→ 在庫を確保 → 与信 → confirmed（コミット）
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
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
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", s.create)
	svc.Serve(svc.Handler(mux))
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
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
	if err != nil || code != 201 {
		status = "failed"
	} else {
		var payCall, payApp time.Duration
		code, payCall, payApp, err = s.call(ctx, s.paymentURL+"/authorizations", map[string]any{"order_id": id, "amount": req.Amount})
		t.Add("pay", payCall)
		t.Add("pay_app", payApp)
		if err != nil || code != 201 {
			status = "failed" // 補償（在庫を戻す）はステップ5で足す
		}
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

// call は JSON を POST し、状態コード・呼び出しの時間・相手の中の処理時間（Server-Timing の app）を返す。
func (s *server) call(ctx context.Context, url string, body any) (int, time.Duration, time.Duration, error) {
	b, _ := json.Marshal(body)
	start := time.Now()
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

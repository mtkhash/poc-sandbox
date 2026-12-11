// payment は決済のサービス（与信の真似）。自分の DB（payments）だけを持つ。
// PAYMENT_DELAY（例 2s）で遅く、PAYMENT_FAIL=1 で必ず 503 にできる（後のステップ用。既定はどちらも無効）
package main

import (
	"context"
	"net/http"
	"os"
	"time"

	"day079/internal/svc"

	"github.com/google/uuid"
)

type authReq struct {
	OrderID uuid.UUID `json:"order_id"`
	Amount  int       `json:"amount"`
}

func main() {
	svc.SetupOTel(context.Background())
	db := svc.Pool(context.Background())
	delay, _ := time.ParseDuration(os.Getenv("PAYMENT_DELAY"))
	fail := os.Getenv("PAYMENT_FAIL") == "1"
	mux := http.NewServeMux()

	mux.HandleFunc("POST /authorizations", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var req authReq
		if err := svc.ReadJSON(r, &req); err != nil {
			svc.Error(w, 400, "bad json")
			return
		}
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if fail {
			svc.Error(w, 503, "payment unavailable")
			return
		}
		_, err := db.Exec(r.Context(), `INSERT INTO payments (order_id, amount, status) VALUES ($1, $2, 'authorized')`, req.OrderID, req.Amount)
		var t svc.Timing
		t.Add("app", time.Since(start))
		t.Set(w)
		if err != nil {
			svc.Error(w, 500, err.Error())
			return
		}
		svc.WriteJSON(w, 201, map[string]any{"order_id": req.OrderID})
	})

	svc.Serve(svc.Handler(mux))
}

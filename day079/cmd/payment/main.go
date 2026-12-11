// payment は決済のサービス（与信の真似）。自分の DB（payments）だけを持つ。
// PAYMENT_DELAY（例 2s）で遅く、PAYMENT_FAIL=1 で必ず 503 にできる（後のステップ用。既定はどちらも無効）
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"day079/internal/svc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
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
	// 届いた要求の数と、主キーの重複で断った数（day79 ステップ4。リトライ・ブレーカーで決済に届く数を数える）
	var received, dups atomic.Int64
	mux.HandleFunc("GET /debug/received", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "{\"received\":%d,\"duplicates\":%d}\n", received.Load(), dups.Load())
	})

	mux.HandleFunc("POST /authorizations", func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		start := time.Now()
		var req authReq
		if err := svc.ReadJSON(r, &req); err != nil {
			svc.Error(w, 400, "bad json")
			return
		}
		// 呼ぶ側が諦めて切っても、処理は最後まで続ける（外の決済会社は、こちらが諦めたことを知らない）。
		// 待ちも INSERT も切断で止めないので、order がタイムアウトした後に与信が取れることがある（day79 ステップ4）
		ctx := context.WithoutCancel(r.Context())
		if delay > 0 {
			time.Sleep(delay)
		}
		if fail {
			svc.Error(w, 503, "payment unavailable")
			return
		}
		_, err := db.Exec(ctx, `INSERT INTO payments (order_id, amount, status) VALUES ($1, $2, 'authorized')`, req.OrderID, req.Amount)
		var t svc.Timing
		t.Add("app", time.Since(start))
		t.Set(w)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			dups.Add(1) // 同じ注文の与信はもう取れている（リトライの2回目以降）
			svc.Error(w, 409, "already authorized")
			return
		}
		if err != nil {
			svc.Error(w, 500, err.Error())
			return
		}
		svc.WriteJSON(w, 201, map[string]any{"order_id": req.OrderID})
	})

	svc.Serve(svc.Handler(mux))
}

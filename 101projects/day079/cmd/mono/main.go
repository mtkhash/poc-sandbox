// mono は比べる相手のモノリス版。同じ処理を1つのプロセス・1つの DB・1つのトランザクションで行う（COMMIT は1回）。
package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"day079/internal/svc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type orderReq struct {
	SKU    string `json:"sku"`
	Qty    int    `json:"qty"`
	Amount int    `json:"amount"`
}

var errNoStock = errors.New("no stock")

func main() {
	svc.SetupOTel(context.Background())
	db := svc.Pool(context.Background())
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var req orderReq
		if err := svc.ReadJSON(r, &req); err != nil {
			svc.Error(w, 400, "bad json")
			return
		}
		id := uuid.New()
		t0 := time.Now()
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO orders (id, sku, qty, amount, status) VALUES ($1, $2, $3, $4, 'pending')`, id, req.SKU, req.Qty, req.Amount); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `UPDATE stock SET qty = qty - $2 WHERE sku = $1 AND qty >= $2`, req.SKU, req.Qty)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return errNoStock // ROLLBACK 1つで全部が戻る
			}
			if _, err := tx.Exec(ctx, `INSERT INTO reservations (order_id, sku, qty) VALUES ($1, $2, $3)`, id, req.SKU, req.Qty); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO payments (order_id, amount, status) VALUES ($1, $2, 'authorized')`, id, req.Amount); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE orders SET status = 'confirmed' WHERE id = $1`, id)
			return err
		})
		var t svc.Timing
		t.Add("db", time.Since(t0))
		t.Set(w)
		switch {
		case errors.Is(err, errNoStock):
			svc.Error(w, 409, "out of stock")
		case err != nil:
			svc.Error(w, 500, err.Error())
		default:
			svc.WriteJSON(w, 201, map[string]any{"id": id, "status": "confirmed"})
		}
	})
	svc.Serve(svc.Handler(mux))
}

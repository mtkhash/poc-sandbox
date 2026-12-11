// inventory は在庫のサービス。自分の DB（stock・reservations）だけを持つ。
package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"day079/internal/svc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type reserveReq struct {
	OrderID uuid.UUID `json:"order_id"`
	SKU     string    `json:"sku"`
	Qty     int       `json:"qty"`
}

var errNoStock = errors.New("no stock")

func main() {
	svc.SetupOTel(context.Background())
	db := svc.Pool(context.Background())
	mux := http.NewServeMux()

	// 在庫を減らして確保する。stock の更新と reservations の行は1つのトランザクション
	mux.HandleFunc("POST /reservations", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var req reserveReq
		if err := svc.ReadJSON(r, &req); err != nil {
			svc.Error(w, 400, "bad json")
			return
		}
		err := reserve(r.Context(), db, req)
		var t svc.Timing
		t.Add("app", time.Since(start))
		t.Set(w)
		var pgErr *pgconn.PgError
		switch {
		case errors.As(err, &pgErr) && pgErr.Code == "23505":
			// 同じ注文の確保はもうある（outbox の係が呼び直した時。day79 ステップ5）。在庫は減らさず、成功として返す
			svc.WriteJSON(w, 200, map[string]any{"order_id": req.OrderID, "already": true})
		case errors.Is(err, errNoStock):
			svc.Error(w, 409, "out of stock")
		case err != nil:
			svc.Error(w, 500, err.Error())
		default:
			svc.WriteJSON(w, 201, map[string]any{"order_id": req.OrderID})
		}
	})

	// 補償: 確保を戻す（ステップ5で使う）。なければ何もしない（冪等）
	mux.HandleFunc("DELETE /reservations/{order_id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("order_id"))
		if err != nil {
			svc.Error(w, 400, "bad id")
			return
		}
		if err := release(r.Context(), db, id); err != nil {
			svc.Error(w, 500, err.Error())
			return
		}
		w.WriteHeader(204)
	})

	svc.Serve(svc.Handler(mux))
}

func reserve(ctx context.Context, db *pgxpool.Pool, req reserveReq) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE stock SET qty = qty - $2 WHERE sku = $1 AND qty >= $2`, req.SKU, req.Qty)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNoStock
		}
		_, err = tx.Exec(ctx, `INSERT INTO reservations (order_id, sku, qty) VALUES ($1, $2, $3)`, req.OrderID, req.SKU, req.Qty)
		return err
	})
}

func release(ctx context.Context, db *pgxpool.Pool, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var sku string
		var qty int
		err := tx.QueryRow(ctx, `DELETE FROM reservations WHERE order_id = $1 RETURNING sku, qty`, id).Scan(&sku, &qty)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE stock SET qty = qty + $2 WHERE sku = $1`, sku, qty)
		return err
	})
}

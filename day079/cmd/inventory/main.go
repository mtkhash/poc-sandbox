// inventory は在庫のサービス。自分の DB（stock・reservations）だけを持つ。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	ecv1 "day079/gen/ec/v1"
	"day079/gen/ec/v1/ecv1connect"
	"day079/internal/svc"

	"connectrpc.com/connect/v2"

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

// readReserve は REST の確保の本文を読む。INVENTORY_SCHEMA で「先に出した新しい在庫」を真似る（day79 ステップ7。既定は今の形）
//   - v2: 項目名を quantity に変えた。古い order の qty は知らない項目として黙って捨てる
//   - v2strict: v2 ＋ 知らない項目を断り、quantity は 1 以上（400）
//   - both: 足してから消す。quantity があればそれ、なければ qty を読む
func readReserve(r *http.Request, schema string) (reserveReq, error) {
	var req reserveReq
	if schema == "" {
		err := svc.ReadJSON(r, &req)
		return req, err
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return req, err
	}
	var v2 struct {
		OrderID  uuid.UUID `json:"order_id"`
		SKU      string    `json:"sku"`
		Quantity int       `json:"quantity"`
		Qty      *int      `json:"qty,omitempty"` // both の時だけ使う
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if schema == "v2strict" {
		var strict struct {
			OrderID  uuid.UUID `json:"order_id"`
			SKU      string    `json:"sku"`
			Quantity int       `json:"quantity"`
		}
		dec.DisallowUnknownFields()
		if err := dec.Decode(&strict); err != nil {
			return req, err
		}
		v2.OrderID, v2.SKU, v2.Quantity = strict.OrderID, strict.SKU, strict.Quantity
	} else if err := dec.Decode(&v2); err != nil {
		return req, err
	}
	q := v2.Quantity
	if schema == "both" && q == 0 && v2.Qty != nil {
		q = *v2.Qty
	}
	if schema == "v2strict" && q < 1 {
		return req, errors.New("quantity must be >= 1")
	}
	log.Printf("schema=%s read quantity=%d body=%s", schema, q, bytes.TrimSpace(body))
	return reserveReq{OrderID: v2.OrderID, SKU: v2.SKU, Qty: q}, nil
}

func main() {
	svc.SetupOTel(context.Background())
	db := svc.Pool(context.Background())
	schema := os.Getenv("INVENTORY_SCHEMA")
	mux := http.NewServeMux()

	// 在庫を減らして確保する。stock の更新と reservations の行は1つのトランザクション
	mux.HandleFunc("POST /reservations", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		req, err := readReserve(r, schema)
		if err != nil {
			svc.Error(w, 400, "bad json: "+err.Error())
			return
		}
		code, err := reserveOutcome(r.Context(), db, req)
		var t svc.Timing
		t.Add("app", time.Since(start))
		t.Set(w)
		switch code {
		case 200:
			svc.WriteJSON(w, 200, map[string]any{"order_id": req.OrderID, "already": true})
		case 201:
			svc.WriteJSON(w, 201, map[string]any{"order_id": req.OrderID})
		case 409:
			svc.Error(w, 409, "out of stock")
		default:
			svc.Error(w, 500, err.Error())
		}
	})

	// 同じ確保を gRPC（Connect）でも受ける（day79 ステップ6）。中の処理は REST と同じ reserveOutcome
	svc.MountRPC(mux, func(srv *connect.Server) {
		ecv1connect.RegisterInventoryServiceHandler(srv, &rpcInventory{db: db})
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

// reserveOutcome は確保して、REST の状態コードで結果を返す（200 = もうあった・201 = 確保した・409 = 在庫なし・500）。
// REST と gRPC で共通（day79 ステップ6）
func reserveOutcome(ctx context.Context, db *pgxpool.Pool, req reserveReq) (int, error) {
	err := reserve(ctx, db, req)
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		// 同じ注文の確保はもうある（outbox の係が呼び直した時。day79 ステップ5）。在庫は減らさず、成功として返す
		return 200, nil
	case errors.Is(err, errNoStock):
		return 409, err
	case err != nil:
		return 500, err
	}
	return 201, nil
}

type rpcInventory struct{ db *pgxpool.Pool }

func (s *rpcInventory) Reserve(ctx context.Context, in *ecv1.ReserveRequest) (*ecv1.ReserveResponse, error) {
	start := time.Now()
	id, err := uuid.Parse(in.GetOrderId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad order_id")
	}
	code, err := reserveOutcome(ctx, s.db, reserveReq{OrderID: id, SKU: in.GetSku(), Qty: int(in.GetQty())})
	svc.SetRPCApp(ctx, time.Since(start))
	switch code {
	case 200, 201:
		return &ecv1.ReserveResponse{OrderId: in.GetOrderId(), Already: code == 200}, nil
	case 409:
		return nil, connect.NewError(connect.CodeFailedPrecondition, "out of stock")
	}
	return nil, connect.NewError(connect.CodeInternal, err.Error())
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

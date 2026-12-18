// 補償・突き合わせ・outbox（day79 ステップ5）
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"day079/internal/svc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// do は method で url を呼び、状態コードと本文を返す。補償・突き合わせ・outbox の係が使う（要求の上限は呼ぶ側の ctx で決める）
func (s *server) do(ctx context.Context, method, url string, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b, nil
}

// compensateOrder は、在庫の確保を戻し、決済に取り消しを送る。客の要求が切れても最後まで送る。
// 補償も失敗しうるので、成功・失敗を数えてログに残す（止まった分は突き合わせで拾う）
func (s *server) compensateOrder(ctx context.Context, id uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for _, c := range []struct{ method, url string }{
		{"DELETE", s.inventoryURL + "/reservations/" + id.String()},
		{"POST", s.paymentURL + "/authorizations/" + id.String() + "/void"},
	} {
		code, _, err := s.do(ctx, c.method, c.url, nil)
		if err != nil || code >= 300 {
			s.compFail.Add(1)
			log.Printf("compensate %s %s: code=%d err=%v", c.method, c.url, code, err)
			continue
		}
		s.compOK.Add(1)
	}
}

// authStatus は決済に与信の状態を聞く（相手の DB は読まない）。ない時は ""
func (s *server) authStatus(ctx context.Context, id uuid.UUID) (string, error) {
	code, b, err := s.do(ctx, "GET", s.paymentURL+"/authorizations/"+id.String(), nil)
	if err != nil {
		return "", err
	}
	if code == 404 {
		return "", nil
	}
	if code != 200 {
		return "", fmt.Errorf("status %d", code)
	}
	var v struct{ Status string }
	_ = json.Unmarshal(b, &v)
	return v.Status, nil
}

// reconcile は突き合わせを1回流す。failed の注文ごとに決済に聞き、与信が残っていれば取り消す
func (s *server) reconcile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.db.Query(ctx, `SELECT id FROM orders WHERE status = 'failed'`)
	if err != nil {
		svc.Error(w, 500, err.Error())
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		svc.Error(w, 500, err.Error())
		return
	}
	found, fixed, errs := 0, 0, 0
	start := time.Now()
	for _, id := range ids {
		st, err := s.authStatus(ctx, id)
		if err != nil {
			errs++
			continue
		}
		if st != "authorized" {
			continue
		}
		found++
		code, _, err := s.do(ctx, "POST", s.paymentURL+"/authorizations/"+id.String()+"/void", nil)
		if err == nil && code == 200 {
			if st, _ := s.authStatus(ctx, id); st == "voided" {
				fixed++
			}
		}
	}
	svc.WriteJSON(w, 200, map[string]any{"checked": len(ids), "found": found, "fixed": fixed, "errors": errs, "ms": time.Since(start).Milliseconds()})
}

// get は注文の状態を返す（outbox で 202 を返した後に、客が確かめる口）
func (s *server) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		svc.Error(w, 400, "bad id")
		return
	}
	var st string
	err = s.db.QueryRow(r.Context(), `SELECT status FROM orders WHERE id = $1`, id).Scan(&st)
	if errors.Is(err, pgx.ErrNoRows) {
		svc.Error(w, 404, "not found")
		return
	}
	if err != nil {
		svc.Error(w, 500, err.Error())
		return
	}
	svc.WriteJSON(w, 200, map[string]any{"id": id, "status": st})
}

// createAsync は outbox の受け付け。orders（pending）と outbox の行を1つのトランザクションで書き、在庫・決済は呼ばずに 202 を返す
func (s *server) createAsync(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req orderReq
	if err := svc.ReadJSON(r, &req); err != nil {
		svc.Error(w, 400, "bad json")
		return
	}
	id := uuid.New()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO orders (id, sku, qty, amount, status) VALUES ($1, $2, $3, $4, 'pending')`, id, req.SKU, req.Qty, req.Amount); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO outbox (order_id, sku, qty, amount, step) VALUES ($1, $2, $3, $4, 'reserve')`, id, req.SKU, req.Qty, req.Amount)
		return err
	})
	if err != nil {
		svc.Error(w, 500, err.Error())
		return
	}
	svc.WriteJSON(w, 202, map[string]any{"id": id, "status": "pending"})
}

const outboxDDL = `CREATE TABLE IF NOT EXISTS outbox (
  order_id uuid PRIMARY KEY,
  sku text NOT NULL,
  qty int NOT NULL,
  amount int NOT NULL,
  step text NOT NULL, -- reserve / pay
  attempts int NOT NULL DEFAULT 0,
  next_at timestamptz NOT NULL DEFAULT now(),
  last_error text
)`

// startOutbox は表を用意し、裏の係を 8 本動かす
func (s *server) startOutbox(ctx context.Context) {
	if _, err := s.db.Exec(ctx, outboxDDL); err != nil {
		log.Fatalf("outbox: %v", err)
	}
	for range 8 {
		go func() {
			for {
				worked, err := s.outboxOnce(ctx)
				if err != nil {
					log.Printf("outbox: %v", err)
				}
				if !worked {
					time.Sleep(100 * time.Millisecond)
				}
			}
		}()
	}
}

// outboxOnce は、期限の来た行を1つ（ほかの係が取った行は飛ばして）取り、1歩進める。
// 失敗したら間隔を伸ばして（100ms から倍々、上限 5s）、回数の上限なしで繰り返す
func (s *server) outboxOnce(ctx context.Context) (bool, error) {
	worked := false
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var id uuid.UUID
		var sku, step string
		var qty, amount, attempts int
		err := tx.QueryRow(ctx, `SELECT order_id, sku, qty, amount, step, attempts FROM outbox
			WHERE next_at <= now() ORDER BY next_at LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &sku, &qty, &amount, &step, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		worked = true
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var final string // confirmed / failed（終わった時だけ）
		var stepErr error
		switch step {
		case "reserve":
			code, _, err := s.do(cctx, "POST", s.inventoryURL+"/reservations", map[string]any{"order_id": id, "sku": sku, "qty": qty})
			switch {
			case err != nil || code >= 500:
				stepErr = fmt.Errorf("reserve: code=%d err=%v", code, err)
			case code == 409:
				final = "failed" // 在庫がない。確保していないので戻す物もない
			default: // 201 か、確保の重複（200）
				step = "pay"
				attempts = -1
			}
		}
		if step == "pay" && final == "" && stepErr == nil {
			code, b, err := s.do(cctx, "POST", s.paymentURL+"/authorizations", map[string]any{"order_id": id, "amount": amount})
			switch {
			case err != nil || code >= 500:
				stepErr = fmt.Errorf("pay: code=%d err=%v", code, err)
			case code == 201:
				final = "confirmed"
			case code == 409:
				// 同じ order_id の行が決済にもうある: 与信済みなら成功（前の回が届いていた）、取り消し済みなら失敗
				var v struct{ Status string }
				_ = json.Unmarshal(b, &v)
				if v.Status == "authorized" {
					final = "confirmed"
				} else {
					final = "failed"
				}
			default:
				final = "failed"
			}
			if final == "failed" {
				s.compensateOrder(ctx, id)
			}
		}
		if final != "" {
			if _, err := tx.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1`, id, final); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM outbox WHERE order_id = $1`, id)
			return err
		}
		attempts++
		backoff := min(100*time.Millisecond<<min(attempts, 10), 5*time.Second)
		msg := ""
		if stepErr != nil {
			msg = stepErr.Error()
		}
		_, err = tx.Exec(ctx, `UPDATE outbox SET step = $2, attempts = $3, next_at = now() + $4::interval, last_error = $5 WHERE order_id = $1`,
			id, step, attempts, backoff.String(), msg)
		return err
	})
	return worked, err
}

// payment は決済のサービス（与信の真似）。自分の DB（payments）だけを持つ。
// PAYMENT_DELAY（例 2s）で遅く、PAYMENT_FAIL=1 で必ず 503 にできる（後のステップ用。既定はどちらも無効）
// 取り消し（void）は PAYMENT_VOID で2通り（day79 ステップ5）: naive（既定。行があれば voided にするだけ）・tombstone（行がなければ voided の印を先に置く）
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	ecv1 "day079/gen/ec/v1"
	"day079/gen/ec/v1/ecv1connect"
	"day079/internal/svc"

	"connectrpc.com/connect/v2"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	// 取り消しの数（day79 ステップ5）: 届いた数・取り消す行がなかった数（追い越し）・印が先にあって与信を断った数
	var voids, voidMissing, voidedFirst atomic.Int64
	mux.HandleFunc("GET /debug/received", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "{\"received\":%d,\"duplicates\":%d,\"voids\":%d,\"void_missing\":%d,\"voided_first\":%d}\n",
			received.Load(), dups.Load(), voids.Load(), voidMissing.Load(), voidedFirst.Load())
	})
	tombstone := os.Getenv("PAYMENT_VOID") == "tombstone"

	// 与信の状態を返す（day79 ステップ5。突き合わせ・outbox の重複の確かめで、order が相手の DB を読まずに聞く口）
	mux.HandleFunc("GET /authorizations/{order_id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("order_id"))
		if err != nil {
			svc.Error(w, 400, "bad id")
			return
		}
		var st string
		err = db.QueryRow(r.Context(), `SELECT status FROM payments WHERE order_id = $1`, id).Scan(&st)
		if errors.Is(err, pgx.ErrNoRows) {
			svc.Error(w, 404, "not found")
			return
		}
		if err != nil {
			svc.Error(w, 500, err.Error())
			return
		}
		svc.WriteJSON(w, 200, map[string]any{"order_id": id, "status": st})
	})

	// 取り消し（補償。day79 ステップ5）。PAYMENT_DELAY は掛けない。
	// naive: 行があれば voided にするだけ。与信がまだ処理中（行がない）なら何もしない＝後から来る与信を止められない（追い越し）
	// tombstone: 行がなければ voided の行を印として先に置く。後から来た与信の INSERT は主キーで断られ、与信しない
	mux.HandleFunc("POST /authorizations/{order_id}/void", func(w http.ResponseWriter, r *http.Request) {
		voids.Add(1)
		id, err := uuid.Parse(r.PathValue("order_id"))
		if err != nil {
			svc.Error(w, 400, "bad id")
			return
		}
		var tag pgconn.CommandTag
		if tombstone {
			tag, err = db.Exec(r.Context(), `INSERT INTO payments (order_id, amount, status) VALUES ($1, 0, 'voided')
				ON CONFLICT (order_id) DO UPDATE SET status = 'voided'`, id)
		} else {
			tag, err = db.Exec(r.Context(), `UPDATE payments SET status = 'voided' WHERE order_id = $1`, id)
		}
		if err != nil {
			svc.Error(w, 500, err.Error())
			return
		}
		if !tombstone && tag.RowsAffected() == 0 {
			voidMissing.Add(1)
		}
		svc.WriteJSON(w, 200, map[string]any{"order_id": id, "rows": tag.RowsAffected()})
	})

	authorize := func(ctx context.Context, req authReq) (int, string, error) {
		received.Add(1)
		// 呼ぶ側が諦めて切っても、処理は最後まで続ける（外の決済会社は、こちらが諦めたことを知らない）。
		// 待ちも INSERT も切断で止めないので、order がタイムアウトした後に与信が取れることがある（day79 ステップ4）
		ctx = context.WithoutCancel(ctx)
		if delay > 0 {
			time.Sleep(delay)
		}
		if fail {
			return 503, "", errors.New("payment unavailable")
		}
		_, err := db.Exec(ctx, `INSERT INTO payments (order_id, amount, status) VALUES ($1, $2, 'authorized')`, req.OrderID, req.Amount)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// 同じ注文の行がもうある。与信済み（リトライの2回目以降）か、先に取り消しの印が置かれた（tombstone。day79 ステップ5）
			var st string
			_ = db.QueryRow(ctx, `SELECT status FROM payments WHERE order_id = $1`, req.OrderID).Scan(&st)
			if st == "voided" {
				voidedFirst.Add(1)
				return 409, st, errors.New("voided")
			}
			dups.Add(1)
			return 409, st, errors.New("already authorized")
		}
		if err != nil {
			return 500, "", err
		}
		return 201, "authorized", nil
	}

	mux.HandleFunc("POST /authorizations", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var req authReq
		if err := svc.ReadJSON(r, &req); err != nil {
			svc.Error(w, 400, "bad json")
			return
		}
		code, st, err := authorize(r.Context(), req)
		var t svc.Timing
		t.Add("app", time.Since(start))
		t.Set(w)
		switch code {
		case 201:
			svc.WriteJSON(w, 201, map[string]any{"order_id": req.OrderID})
		case 409:
			svc.WriteJSON(w, 409, map[string]string{"error": err.Error(), "status": st})
		default:
			svc.Error(w, code, err.Error())
		}
	})

	// 同じ与信を gRPC（Connect）でも受ける（day79 ステップ6）。中の処理は REST と同じ authorize
	svc.MountRPC(mux, func(srv *connect.Server) {
		ecv1connect.RegisterPaymentServiceHandler(srv, rpcPayment(authorize))
	})

	svc.Serve(svc.Handler(mux))
}

// rpcPayment は gRPC の与信の口（day79 ステップ6）。REST の状態コードを gRPC の状態に写す
type rpcPayment func(context.Context, authReq) (int, string, error)

func (f rpcPayment) Authorize(ctx context.Context, in *ecv1.AuthorizeRequest) (*ecv1.AuthorizeResponse, error) {
	start := time.Now()
	id, err := uuid.Parse(in.GetOrderId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "bad order_id")
	}
	code, _, err := f(ctx, authReq{OrderID: id, Amount: int(in.GetAmount())})
	svc.SetRPCApp(ctx, time.Since(start))
	switch code {
	case 201:
		return &ecv1.AuthorizeResponse{OrderId: in.GetOrderId()}, nil
	case 409:
		return nil, connect.NewError(connect.CodeAlreadyExists, err.Error())
	case 503:
		return nil, connect.NewError(connect.CodeUnavailable, err.Error())
	}
	return nil, connect.NewError(connect.CodeInternal, err.Error())
}

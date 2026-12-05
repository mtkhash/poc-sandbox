// day72 の小さな店。注文 → Stripe Checkout → webhook で paid にする。
// 何がいつ届いたかを arrivals に残し、ステップ1（success_url と webhook の順）とステップ2（署名）を測る。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stripe/stripe-go/v85"
	"github.com/stripe/stripe-go/v85/webhook"
)

type app struct {
	db     *pgxpool.Pool
	sc     *stripe.Client
	secret string // whsec_
	base   string
	mode   string // ステップ3の書き方 A〜D
}

func main() {
	ctx := context.Background()
	db, err := pgxpool.New(ctx, env("DATABASE_URL", "postgres://app:app@127.0.0.1:5472/shop"))
	if err != nil {
		log.Fatal(err)
	}
	a := &app{
		db:     db,
		sc:     stripe.NewClient(mustEnv("STRIPE_SECRET_KEY")),
		secret: mustEnv("STRIPE_WEBHOOK_SECRET"),
		base:   env("BASE_URL", "http://localhost:8072"),
		mode:   env("WEBHOOK_MODE", "D"),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.index)
	mux.HandleFunc("POST /checkout", a.checkout)
	mux.HandleFunc("GET /success", a.success)
	mux.HandleFunc("POST /webhook", a.webhook)
	addr := env("ADDR", "127.0.0.1:8072")
	log.Printf("listen %s (stripe API %s, mode %s, pool %d)", addr, stripe.APIVersion, a.mode, db.Config().MaxConns)
	log.Fatal(http.ListenAndServe(addr, mux))
}

var page = template.Must(template.New("").Parse(`<!doctype html><meta charset="utf-8"><title>day72 の店</title>
<h1>{{.Title}}</h1>{{if .Order}}<p id="status">注文 {{.Order.ID}}: {{.Order.Status}}</p>{{end}}
<form method="post" action="/checkout"><button id="buy">コーヒー豆 200g を買う（1,200円）</button></form>`))

type order struct {
	ID     int64
	Status string
}

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	page.Execute(w, map[string]any{"Title": "day72 の店"})
}

// 注文を pending で作り、Checkout Session へリダイレクトする
func (a *app) checkout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var id int64
	if err := a.db.QueryRow(ctx, `insert into orders(item, amount) values('coffee-200g', 1200) returning id`).Scan(&id); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s, err := a.sc.V1CheckoutSessions.Create(ctx, &stripe.CheckoutSessionCreateParams{
		Mode:               stripe.String("payment"),
		PaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		ClientReferenceID:  stripe.String(strconv.FormatInt(id, 10)),
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
				Currency:    stripe.String("jpy"),
				UnitAmount:  stripe.Int64(1200),
				ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripe.String("コーヒー豆 200g")},
			},
		}},
		SuccessURL: stripe.String(a.base + "/success?session_id={CHECKOUT_SESSION_ID}"),
		CancelURL:  stripe.String(a.base + "/"),
	})
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	a.db.Exec(ctx, `update orders set session_id=$1 where id=$2`, s.ID, id)
	http.Redirect(w, r, s.URL, http.StatusSeeOther)
}

// ブラウザが戻ってきた。届いた時刻を残し、今の注文の状態を見せるだけ（paid にはしない）
func (a *app) success(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sid := r.URL.Query().Get("session_id")
	a.db.Exec(ctx, `insert into arrivals(kind, session_id) values('success_url', $1)`, sid)
	var o order
	err := a.db.QueryRow(ctx, `select id, status from orders where session_id=$1`, sid).Scan(&o.ID, &o.Status)
	if err != nil {
		http.Error(w, "注文が見つからない", 404)
		return
	}
	page.Execute(w, map[string]any{"Title": "ありがとうございます", "Order": o})
}

// Stripe からの知らせ。生の本文で署名を確かめてから、注文に反映する
func (a *app) webhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		http.Error(w, "read", 400)
		return
	}
	if os.Getenv("LAB_CAPTURE") != "" { // day72 ステップ2: 本物の配信を1通ずつ記録する（既定では閉じている）
		capture(r.Header.Get("Stripe-Signature"), body)
	}
	// アカウントのイベントの版（2026-11-18.endive）と stripe-go v85.2.0 の版（2026-05-27.dahlia）が違うと、
	// ConstructEvent は署名が正しくても断る（day72 ステップ1）。署名と時刻は確かめ、版の違いだけを許す。
	// 読む欄は id・payment_status・payment_intent だけで、版で形が変わる欄には頼らない
	ev, err := webhook.ConstructEventWithOptions(body, r.Header.Get("Stripe-Signature"), a.secret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		a.db.Exec(ctx, `insert into arrivals(kind, sig_ok, note) values('webhook', false, $1)`, err.Error())
		http.Error(w, "signature", 400)
		return
	}
	var sid string
	if ev.Type == "checkout.session.completed" {
		var s stripe.CheckoutSession
		if err := s.UnmarshalJSON(ev.Data.Raw); err == nil {
			sid = s.ID
			if err := a.fulfill(ctx, ev.ID, &s); err != nil {
				http.Error(w, err.Error(), 500) // Stripe は送り直す
				return
			}
		}
	}
	a.db.Exec(ctx, `insert into arrivals(kind, session_id, event_id, event_type, sig_ok, note) values('webhook', nullif($1,''), $2, $3, true, $4)`,
		sid, ev.ID, string(ev.Type), "created="+time.Unix(ev.Created, 0).UTC().Format(time.RFC3339))
	w.WriteHeader(200)
}

// day72 ステップ3: 同じイベントが何度も・同時に届いた時の4つの書き方。WEBHOOK_MODE で選ぶ（既定 D）
// 発送（shipped+1）は 50ms かかる外の仕事とみなす
func (a *app) fulfill(ctx context.Context, evID string, s *stripe.CheckoutSession) error {
	if s.PaymentStatus != "paid" {
		return nil
	}
	pi := ""
	if s.PaymentIntent != nil {
		pi = s.PaymentIntent.ID
	}
	ship := func(q interface {
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	}) error {
		time.Sleep(50 * time.Millisecond)
		_, err := q.Exec(ctx, `update orders set shipped=shipped+1 where session_id=$1`, s.ID)
		return err
	}
	markPaid := `update orders set status='paid', paid_at=now(), payment_intent=$2 where session_id=$1`
	switch a.mode {
	case "A": // そのまま: 来るたびに発送
		if _, err := a.db.Exec(ctx, markPaid, s.ID, pi); err != nil {
			return err
		}
		return ship(a.db)
	case "B": // 確かめてから: 読んでから書くまでに隙間がある
		var st string
		if err := a.db.QueryRow(ctx, `select status from orders where session_id=$1`, s.ID).Scan(&st); err != nil {
			return err
		}
		if st != "pending" {
			return nil
		}
		if err := ship(a.db); err != nil {
			return err
		}
		_, err := a.db.Exec(ctx, markPaid, s.ID, pi)
		return err
	case "C": // 条件付きの更新: pending → paid を1文で。変えた1つだけが発送する
		tag, err := a.db.Exec(ctx, markPaid+` and status='pending'`, s.ID, pi)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return ship(a.db)
	default: // D 処理済みの表: evt_ を同じトランザクションで書く（day42 と同じ）
		tx, err := a.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		tag, err := tx.Exec(ctx, `insert into processed_events(event_id) values($1) on conflict do nothing`, evID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // 処理済み
		}
		if _, err := tx.Exec(ctx, markPaid, s.ID, pi); err != nil {
			return err
		}
		if err := ship(tx); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
}

func capture(sig string, body []byte) {
	b, _ := json.Marshal(map[string]string{"sig": sig, "body": string(body)})
	os.WriteFile("../logs/captured.json", b, 0o600)
	var t struct{ Type string }
	if json.Unmarshal(body, &t) == nil { // 種類ごとにも残す（ステップ3は checkout.session.completed を使う）
		os.WriteFile("../logs/captured-"+t.Type+".json", b, 0o600)
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		fmt.Fprintf(os.Stderr, "%s がない（day072/.env を見る）\n", k)
		os.Exit(1)
	}
	return v
}

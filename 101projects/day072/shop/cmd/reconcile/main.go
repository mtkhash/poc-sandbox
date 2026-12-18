// ステップ5: 突き合わせ。Stripe で払われた Checkout と店の注文を比べ、webhook の取りこぼしを見つける。
// -fix で、取りこぼした注文を webhook と同じ条件付きの更新（ステップ3の C）で paid にして発送する。
// cd shop && (set -a; . ../.env; set +a; go run ./cmd/reconcile [-hours 72] [-fix])
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stripe/stripe-go/v85"
)

func main() {
	hours := flag.Int("hours", 72, "何時間前までの Checkout を見るか")
	fix := flag.Bool("fix", false, "取りこぼしを paid にする")
	flag.Parse()
	ctx := context.Background()
	sc := stripe.NewClient(os.Getenv("STRIPE_SECRET_KEY"))
	db, err := pgx.Connect(ctx, "postgres://app:app@127.0.0.1:5472/shop")
	if err != nil {
		panic(err)
	}
	params := &stripe.CheckoutSessionListParams{}
	params.CreatedRange = &stripe.RangeQueryParams{GreaterThanOrEqual: time.Now().Add(-time.Duration(*hours) * time.Hour).Unix()}
	var stripePaid, ok, missed, unknown int
	for s, err := range sc.V1CheckoutSessions.List(ctx, params).All(ctx) {
		if err != nil {
			panic(err)
		}
		if s.PaymentStatus != "paid" {
			continue
		}
		stripePaid++
		var id int64
		var st string
		err := db.QueryRow(ctx, `select id, status from orders where session_id=$1`, s.ID).Scan(&id, &st)
		switch {
		case err == pgx.ErrNoRows:
			unknown++ // stripe trigger など、店を通らない Checkout
		case st == "paid":
			ok++
		default:
			missed++
			fmt.Printf("取りこぼし: 注文 %d は Stripe で paid、店では %s\n", id, st)
			if *fix {
				pi := ""
				if s.PaymentIntent != nil {
					pi = s.PaymentIntent.ID
				}
				tag, _ := db.Exec(ctx, `update orders set status='paid', paid_at=now(), payment_intent=$2, shipped=shipped+1 where session_id=$1 and status='pending'`, s.ID, pi)
				fmt.Printf("  → 直した（%d 行）\n", tag.RowsAffected())
			}
		}
	}
	var shopPending int
	db.QueryRow(ctx, `select count(*) from orders where status='pending'`).Scan(&shopPending)
	fmt.Printf("Stripe で paid %d 件: 店も paid %d・取りこぼし %d・店にない %d。店の pending は全部で %d 件（払わずに離れた注文を含む）\n",
		stripePaid, ok, missed, unknown, shopPending)
}

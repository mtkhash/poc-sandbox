// ステップ4: 冪等な受け手。
//
//	go run ./step4 setup
//	go run ./step4 order -n 3 [-msgid] [-twice]   -twice は同じ注文を2回 publish する（送り直しの真似）。-msgid は Nats-Msg-Id を付ける
//	go run ./step4 inventory -mode tx|stock-first|processed-first|none [-crash-at 2] [-for 4s]
//	go run ./step4 info
//
// mode:
//
//	tx              処理済みの記録と在庫を1つのトランザクションで書く
//	stock-first     在庫を引く → (ここで落ちる) → 処理済みを記録、を別々に書く
//	processed-first 処理済みを記録 → (ここで落ちる) → 在庫を引く、を別々に書く
//	none            処理済みを記録しない（ステップ3と同じ）
//
// tx・none は Ack の前に落ちる。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type Order struct {
	ID   int    `json:"id"`
	Item string `json:"item"`
}

const dsn = "postgres://postgres:lab@localhost:5442/shop"

var start = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("%5.2fs  %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, a...))
}

func main() {
	nc, err := nats.Connect(nats.DefaultURL)
	if err != nil {
		log.Fatal(err)
	}
	defer nc.Close()
	js, _ := jetstream.New(nc)
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	n := fs.Int("n", 3, "注文の件数")
	msgID := fs.Bool("msgid", false, "Nats-Msg-Id を付ける")
	twice := fs.Bool("twice", false, "同じ注文を2回 publish する")
	mode := fs.String("mode", "tx", "tx|stock-first|processed-first|none")
	crashAt := fs.Int("crash-at", 0, "この id の注文の1回目で落ちる")
	dur := fs.Duration("for", 4*time.Second, "動かす時間")
	quiet := fs.Bool("q", false, "1件ごとの表示をしない")
	fs.Parse(args)

	switch cmd {
	case "setup":
		_ = js.DeleteStream(ctx, "ORDERS")
		// Duplicates: この時間の内に同じ Nats-Msg-Id が来たら、記録帳に入れない（既定 2分）
		s, err := js.CreateStream(ctx, jetstream.StreamConfig{
			Name: "ORDERS", Subjects: []string{"orders.>"}, Duplicates: 2 * time.Minute,
		})
		if err != nil {
			log.Fatal(err)
		}
		if _, err := s.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
			Durable: "inventory", FilterSubject: "orders.created", AckPolicy: jetstream.AckExplicitPolicy,
			AckWait: 2 * time.Second,
		}); err != nil {
			log.Fatal(err)
		}
		if _, err := db.Exec(ctx, `
			DROP TABLE IF EXISTS stock, processed;
			CREATE TABLE stock (item text PRIMARY KEY, n int NOT NULL);
			CREATE TABLE processed (order_id int PRIMARY KEY, at timestamptz NOT NULL DEFAULT now());
			INSERT INTO stock VALUES ('apple', 1000);`); err != nil {
			log.Fatal(err)
		}
		fmt.Println("setup: 在庫 1000・処理済み 0")

	case "order":
		times := 1
		if *twice {
			times = 2
		}
		dup := 0
		for i := 1; i <= *n; i++ {
			b, _ := json.Marshal(Order{ID: i, Item: "apple"})
			for t := 0; t < times; t++ {
				m := nats.NewMsg("orders.created")
				m.Data = b
				if *msgID {
					m.Header.Set(jetstream.MsgIDHeader, fmt.Sprintf("order-%d", i))
				}
				ack, err := js.PublishMsg(ctx, m)
				if err != nil {
					log.Fatal(err)
				}
				if ack.Duplicate {
					dup++
				}
			}
		}
		fmt.Printf("注文: %d 件 × %d 回を publish した（PubAck が重複と返した %d 回）\n", *n, times, dup)

	case "inventory":
		c, _ := js.Consumer(ctx, "ORDERS", "inventory")
		var took []time.Duration
		cc, err := c.Consume(func(m jetstream.Msg) {
			md, _ := m.Metadata()
			var o Order
			json.Unmarshal(m.Data(), &o)
			crash := o.ID == *crashAt && md.NumDelivered == 1
			t := time.Now()
			did := handle(ctx, db, *mode, o, crash)
			took = append(took, time.Since(t))
			if !*quiet {
				logf("在庫: 注文 id=%d（%d 回目）→ %s", o.ID, md.NumDelivered, did)
			}
			if crash {
				logf("在庫: Ack の前に落ちる")
				os.Exit(1)
			}
			m.Ack()
		})
		if err != nil {
			log.Fatal(err)
		}
		time.Sleep(*dur)
		cc.Stop()
		if len(took) > 0 {
			sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
			logf("在庫（%s）: %d 件・DB の処理 中央値 %.3f ms", *mode, len(took), float64(took[len(took)/2].Microseconds())/1000)
		}

	case "info":
		s, _ := js.Stream(ctx, "ORDERS")
		var stock, processed int
		db.QueryRow(ctx, `SELECT n FROM stock WHERE item='apple'`).Scan(&stock)
		db.QueryRow(ctx, `SELECT count(*) FROM processed`).Scan(&processed)
		fmt.Printf("stream ORDERS %d 件・在庫 %d・処理済み %d 件\n", s.CachedInfo().State.Msgs, stock, processed)
	}
}

// 注文を1件処理し、何をしたかを返す。crash が true の時、stock-first・processed-first は2つの書き込みの間で落ちる
func handle(ctx context.Context, db *pgxpool.Pool, mode string, o Order, crash bool) string {
	take := `UPDATE stock SET n = n - 1 WHERE item = $1`
	mark := `INSERT INTO processed (order_id) VALUES ($1) ON CONFLICT DO NOTHING`
	switch mode {
	case "none":
		db.Exec(ctx, take, o.Item)
		return "在庫を引いた"
	case "tx":
		tx, _ := db.Begin(ctx)
		defer tx.Rollback(ctx)
		tag, _ := tx.Exec(ctx, mark, o.ID)
		if tag.RowsAffected() == 0 {
			return "処理済みなので飛ばした"
		}
		tx.Exec(ctx, take, o.Item)
		tx.Commit(ctx)
		return "在庫を引いた（記録と同じトランザクション）"
	case "stock-first":
		var done bool
		db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM processed WHERE order_id = $1)`, o.ID).Scan(&done)
		if done {
			return "処理済みなので飛ばした"
		}
		db.Exec(ctx, take, o.Item)
		if crash {
			logf("在庫: 在庫を引いた後、記録の前に落ちる")
			os.Exit(1)
		}
		db.Exec(ctx, mark, o.ID)
		return "在庫を引いて、記録した"
	case "processed-first":
		tag, _ := db.Exec(ctx, mark, o.ID)
		if tag.RowsAffected() == 0 {
			return "処理済みなので飛ばした"
		}
		if crash {
			logf("在庫: 記録した後、在庫を引く前に落ちる")
			os.Exit(1)
		}
		db.Exec(ctx, take, o.Item)
		return "記録して、在庫を引いた"
	}
	log.Fatalf("mode が違う: %s", mode)
	return ""
}

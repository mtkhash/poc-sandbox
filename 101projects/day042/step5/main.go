// ステップ5: outbox。
//
//	go run ./step5 setup
//	go run ./step5 order -mode direct|outbox [-from 1] [-n 100] [-gap 10ms] [-crash-at 50]
//	go run ./step5 relay [-interval 100ms] [-crash-at 50] [-for 5s]
//	go run ./step5 inventory [-for 5s]
//	go run ./step5 info
//
// direct: 注文を INSERT → publish（-crash-at の注文は、この間で落ちる）
// outbox: BEGIN; INSERT orders; INSERT outbox; COMMIT（-crash-at の注文は、COMMIT の後に落ちる）
// relay:  outbox の未送信を読み、Nats-Msg-Id を付けて publish → sent_at を付ける（-crash-at の outbox の行は、この間で落ちる）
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
	ID        int    `json:"id"`
	Item      string `json:"item"`
	CreatedAt int64  `json:"created_at"` // 注文を DB に書いた時刻（ns）。在庫までの遅れを測る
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
	mode := fs.String("mode", "outbox", "direct|outbox")
	from := fs.Int("from", 1, "最初の注文 id")
	n := fs.Int("n", 100, "最後の注文 id")
	gap := fs.Duration("gap", 10*time.Millisecond, "注文の間隔")
	crashAt := fs.Int("crash-at", 0, "この id で落ちる")
	interval := fs.Duration("interval", 100*time.Millisecond, "relay が outbox を見る間隔")
	dur := fs.Duration("for", 5*time.Second, "動かす時間")
	fs.Parse(args)

	switch cmd {
	case "setup":
		_ = js.DeleteStream(ctx, "ORDERS")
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
			DROP TABLE IF EXISTS stock, processed, orders, outbox;
			CREATE TABLE stock (item text PRIMARY KEY, n int NOT NULL);
			CREATE TABLE processed (order_id int PRIMARY KEY);
			CREATE TABLE orders (id int PRIMARY KEY, item text NOT NULL);
			CREATE TABLE outbox (
				id bigserial PRIMARY KEY, subject text NOT NULL, payload jsonb NOT NULL, sent_at timestamptz
			);
			INSERT INTO stock VALUES ('apple', 1000);`); err != nil {
			log.Fatal(err)
		}
		fmt.Println("setup: 在庫 1000")

	case "order":
		for i := *from; i <= *n; i++ {
			o := Order{ID: i, Item: "apple", CreatedAt: time.Now().UnixNano()}
			b, _ := json.Marshal(o)
			switch *mode {
			case "direct":
				if _, err := db.Exec(ctx, `INSERT INTO orders VALUES ($1, $2)`, o.ID, o.Item); err != nil {
					log.Fatal(err)
				}
				if i == *crashAt {
					logf("注文: id=%d を DB に書いた後、publish の前に落ちる", i)
					os.Exit(1)
				}
				if _, err := js.Publish(ctx, "orders.created", b); err != nil {
					log.Fatal(err)
				}
			case "outbox":
				tx, err := db.Begin(ctx)
				if err != nil {
					log.Fatal(err)
				}
				tx.Exec(ctx, `INSERT INTO orders VALUES ($1, $2)`, o.ID, o.Item)
				tx.Exec(ctx, `INSERT INTO outbox (subject, payload) VALUES ('orders.created', $1)`, b)
				if err := tx.Commit(ctx); err != nil {
					log.Fatal(err)
				}
				if i == *crashAt {
					logf("注文: id=%d を COMMIT した後に落ちる", i)
					os.Exit(1)
				}
			}
			time.Sleep(*gap)
		}
		logf("注文（%s）: id %d〜%d を書いた", *mode, *from, *n)

	case "relay":
		sent, dup := 0, 0
		var work []time.Duration // 1回分（取る〜COMMIT）の時間。行があった回だけ
		var rowsPer []int
		deadline := time.Now().Add(*dur)
		for time.Now().Before(deadline) {
			// 1回分をトランザクションで取り、送れた行に sent_at を付けて COMMIT する。
			// SKIP LOCKED: relay を2台にしても、同じ行を同時に取らない
			t0 := time.Now()
			tx, err := db.Begin(ctx)
			if err != nil {
				log.Fatal(err)
			}
			rows, _ := tx.Query(ctx, `SELECT id, subject, payload FROM outbox
				WHERE sent_at IS NULL ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED`)
			type row struct {
				id      int64
				subject string
				payload []byte
			}
			var batch []row
			for rows.Next() {
				var r row
				rows.Scan(&r.id, &r.subject, &r.payload)
				batch = append(batch, r)
			}
			rows.Close()
			for _, r := range batch {
				m := nats.NewMsg(r.subject)
				m.Data = r.payload
				m.Header.Set(jetstream.MsgIDHeader, fmt.Sprintf("outbox-%d", r.id))
				ack, err := js.PublishMsg(ctx, m)
				if err != nil {
					log.Fatal(err)
				}
				if ack.Duplicate {
					dup++
				} else {
					sent++
				}
				if int(r.id) == *crashAt {
					logf("relay: outbox #%d を publish した後、sent_at を付ける前に落ちる（この回の %d 行は COMMIT されない）", r.id, len(batch))
					os.Exit(1)
				}
				tx.Exec(ctx, `UPDATE outbox SET sent_at = now() WHERE id = $1`, r.id)
			}
			tx.Commit(ctx)
			if len(batch) > 0 {
				work = append(work, time.Since(t0))
				rowsPer = append(rowsPer, len(batch))
			}
			time.Sleep(*interval)
		}
		logf("relay: 送った %d・PubAck が重複と返した %d", sent, dup)
		if len(work) > 0 {
			var sw time.Duration
			sr := 0
			for i := range work {
				sw += work[i]
				sr += rowsPer[i]
			}
			logf("relay: 行のあった回 %d・1回の行 平均 %.1f・1回の時間 平均 %.1f ms（1行 %.2f ms）",
				len(work), float64(sr)/float64(len(work)), float64(sw.Microseconds())/1000/float64(len(work)),
				float64(sw.Microseconds())/1000/float64(sr))
		}

	case "inventory":
		c, _ := js.Consumer(ctx, "ORDERS", "inventory")
		var lat []time.Duration
		cc, err := c.Consume(func(m jetstream.Msg) {
			var o Order
			json.Unmarshal(m.Data(), &o)
			tx, _ := db.Begin(ctx)
			defer tx.Rollback(ctx)
			tag, _ := tx.Exec(ctx, `INSERT INTO processed VALUES ($1) ON CONFLICT DO NOTHING`, o.ID)
			if tag.RowsAffected() == 1 {
				tx.Exec(ctx, `UPDATE stock SET n = n - 1 WHERE item = $1`, o.Item)
				tx.Commit(ctx)
				lat = append(lat, time.Duration(time.Now().UnixNano()-o.CreatedAt))
			}
			m.Ack()
		})
		if err != nil {
			log.Fatal(err)
		}
		time.Sleep(*dur)
		cc.Stop()
		if len(lat) > 0 {
			sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
			ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
			logf("在庫: %d 件・注文からの遅れ 中央値 %.1f ms・最大 %.1f ms", len(lat), ms(lat[len(lat)/2]), ms(lat[len(lat)-1]))
		}

	case "info":
		s, _ := js.Stream(ctx, "ORDERS")
		var orders, unsent, stock, processed int
		db.QueryRow(ctx, `SELECT count(*) FROM orders`).Scan(&orders)
		db.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE sent_at IS NULL`).Scan(&unsent)
		db.QueryRow(ctx, `SELECT n FROM stock`).Scan(&stock)
		db.QueryRow(ctx, `SELECT count(*) FROM processed`).Scan(&processed)
		var missing []int
		r, _ := db.Query(ctx, `SELECT id FROM orders WHERE id NOT IN (SELECT order_id FROM processed) ORDER BY id`)
		for r.Next() {
			var id int
			r.Scan(&id)
			missing = append(missing, id)
		}
		fmt.Printf("注文 %d 件・outbox 未送信 %d・stream %d 件・在庫 %d・処理済み %d・在庫が知らない注文 %v\n",
			orders, unsent, s.CachedInfo().State.Msgs, stock, processed, missing)
	}
}

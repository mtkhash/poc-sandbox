// ステップ2: 注文 → 在庫 → 通知を JetStream でつなぐ。
//
//	go run ./step2 setup                 stream と consumer を作り直す
//	go run ./step2 order -n 100 -gap 10ms 注文を n 件 publish する
//	go run ./step2 inventory             orders.created を読み、在庫を引いて inventory.reserved を publish する
//	go run ./step2 notify [-consumer notify] [-name A]  inventory.reserved を読んで通知する
//	go run ./step2 info                  consumer ごとの未処理の件数を出す
//
// 受け手は、2秒何も来なければ件数と遅れをまとめて出して終わる。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type Order struct {
	ID     int    `json:"id"`
	Item   string `json:"item"`
	SentAt int64  `json:"sent_at"` // 注文が publish した時刻（ns）。通知までの遅れを測る
}

func main() {
	nc, err := nats.Connect(nats.DefaultURL)
	if err != nil {
		log.Fatal(err)
	}
	defer nc.Close()
	js, _ := jetstream.New(nc)
	ctx := context.Background()

	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	n := fs.Int("n", 100, "注文の件数")
	gap := fs.Duration("gap", 0, "注文の間隔")
	consumer := fs.String("consumer", "notify", "通知が使う consumer の名前")
	name := fs.String("name", "", "表示用の名前")
	fs.Parse(args)

	switch cmd {
	case "setup":
		_ = js.DeleteStream(ctx, "ORDERS")
		s, err := js.CreateStream(ctx, jetstream.StreamConfig{
			Name: "ORDERS", Subjects: []string{"orders.>", "inventory.>"}, Storage: jetstream.FileStorage,
		})
		if err != nil {
			log.Fatal(err)
		}
		// 受け手ごとのしおり（durable consumer）。見る subject を絞る
		for _, c := range []struct{ name, subj string }{
			{"inventory", "orders.created"}, {"notify", "inventory.reserved"}, {"notify2", "inventory.reserved"},
		} {
			if _, err := s.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
				Durable: c.name, FilterSubject: c.subj, AckPolicy: jetstream.AckExplicitPolicy,
			}); err != nil {
				log.Fatal(err)
			}
		}
		fmt.Println("stream ORDERS と consumer inventory・notify・notify2 を作った")

	case "order":
		for i := 1; i <= *n; i++ {
			b, _ := json.Marshal(Order{ID: i, Item: "apple", SentAt: time.Now().UnixNano()})
			if _, err := js.Publish(ctx, "orders.created", b); err != nil {
				log.Fatal(err)
			}
			time.Sleep(*gap)
		}
		fmt.Printf("注文: %d 件を publish した（PubAck を受け取った）\n", *n)

	case "inventory":
		stock := map[string]int{"apple": 1000}
		run(ctx, js, "inventory", "在庫", func(o Order) {
			stock[o.Item]--
			b, _ := json.Marshal(o)
			if _, err := js.Publish(ctx, "inventory.reserved", b); err != nil {
				log.Fatal(err)
			}
		}, func() { fmt.Printf("在庫: apple の残り %d\n", stock["apple"]) })

	case "notify":
		label := "通知" + *name
		run(ctx, js, *consumer, label, func(Order) {}, nil)

	case "info":
		s, _ := js.Stream(ctx, "ORDERS")
		fmt.Printf("stream: %d 件\n", s.CachedInfo().State.Msgs)
		for _, c := range []string{"inventory", "notify", "notify2"} {
			ci, _ := js.Consumer(ctx, "ORDERS", c)
			i := ci.CachedInfo()
			fmt.Printf("consumer %-9s 未配送 %3d・配って Ack 待ち %d・Ack 済みの位置 %d\n",
				c, i.NumPending, i.NumAckPending, i.AckFloor.Stream)
		}
	}
}

// consumer から読み続け、2秒何も来なければ件数と遅れを出して終わる
func run(ctx context.Context, js jetstream.JetStream, consumer, label string, handle func(Order), done func()) {
	c, err := js.Consumer(ctx, "ORDERS", consumer)
	if err != nil {
		log.Fatal(err)
	}
	var mu sync.Mutex
	var lat []time.Duration
	var ids []int
	last := time.Now()
	cc, err := c.Consume(func(m jetstream.Msg) {
		var o Order
		json.Unmarshal(m.Data(), &o)
		handle(o)
		m.Ack()
		mu.Lock()
		lat = append(lat, time.Duration(time.Now().UnixNano()-o.SentAt))
		ids = append(ids, o.ID)
		last = time.Now()
		mu.Unlock()
	})
	if err != nil {
		log.Fatal(err)
	}
	for {
		time.Sleep(200 * time.Millisecond)
		mu.Lock()
		idle := time.Since(last) > 2*time.Second
		mu.Unlock()
		if idle {
			break
		}
	}
	cc.Stop()
	mu.Lock()
	defer mu.Unlock()
	if len(ids) == 0 {
		fmt.Printf("%s: 0 件\n", label)
		return
	}
	sort.Ints(ids)
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	fmt.Printf("%s: %d 件（id %d〜%d）・注文からの遅れ 中央値 %.2f ms・最大 %.2f ms\n",
		label, len(ids), ids[0], ids[len(ids)-1],
		float64(lat[len(lat)/2].Microseconds())/1000, float64(lat[len(lat)-1].Microseconds())/1000)
	if done != nil {
		done()
	}
}

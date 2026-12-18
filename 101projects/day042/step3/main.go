// ステップ3: ACK と再送・デッドレター。
//
//	go run ./step3 setup [-maxdeliver 3]   stream ORDERS・DLQ と consumer inventory（AckWait 2秒）を作り直し、在庫を 1000 に戻す
//	go run ./step3 order -n 3 [-bad]       注文を publish する（-bad は JSON でない中身を1件）
//	go run ./step3 inventory [-crash-at 2] [-for 5s]  在庫を引いて Ack する。-crash-at の注文は在庫を引いた後、Ack の前に落ちる
//	go run ./step3 dlq [-for 10s]          諦めた知らせ（advisory）を受け、元の注文を DLQ に写す
//	go run ./step3 info
//
// 在庫は stock.txt に置く（落ちても残るように）。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type Order struct {
	ID   int    `json:"id"`
	Item string `json:"item"`
}

const stockFile = "stock.txt"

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

	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	n := fs.Int("n", 3, "注文の件数")
	bad := fs.Bool("bad", false, "JSON でない注文を1件送る")
	maxDeliver := fs.Int("maxdeliver", -1, "配る回数の上限（-1 は無制限）")
	crashAt := fs.Int("crash-at", 0, "この id の注文で、在庫を引いた後 Ack の前に落ちる")
	dur := fs.Duration("for", 5*time.Second, "動かす時間")
	fs.Parse(args)

	switch cmd {
	case "setup":
		for _, s := range []string{"ORDERS", "DLQ"} {
			_ = js.DeleteStream(ctx, s)
		}
		s, err := js.CreateStream(ctx, jetstream.StreamConfig{Name: "ORDERS", Subjects: []string{"orders.>"}})
		if err != nil {
			log.Fatal(err)
		}
		if _, err := js.CreateStream(ctx, jetstream.StreamConfig{Name: "DLQ", Subjects: []string{"dlq.>"}}); err != nil {
			log.Fatal(err)
		}
		if _, err := s.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
			Durable: "inventory", FilterSubject: "orders.created", AckPolicy: jetstream.AckExplicitPolicy,
			AckWait: 2 * time.Second, MaxDeliver: *maxDeliver,
		}); err != nil {
			log.Fatal(err)
		}
		os.WriteFile(stockFile, []byte("1000"), 0o644)
		fmt.Printf("setup: AckWait 2s・MaxDeliver %d・在庫 1000\n", *maxDeliver)

	case "order":
		if *bad {
			js.Publish(ctx, "orders.created", []byte("{broken"))
			fmt.Println("注文: 壊れた注文を1件 publish した")
			return
		}
		for i := 1; i <= *n; i++ {
			b, _ := json.Marshal(Order{ID: i, Item: "apple"})
			js.Publish(ctx, "orders.created", b)
		}
		fmt.Printf("注文: %d 件を publish した\n", *n)

	case "inventory":
		c, _ := js.Consumer(ctx, "ORDERS", "inventory")
		cc, err := c.Consume(func(m jetstream.Msg) {
			md, _ := m.Metadata()
			var o Order
			if err := json.Unmarshal(m.Data(), &o); err != nil {
				// 読めない注文は Ack しない → AckWait の後に再送される
				logf("在庫: stream #%d を受け取った（%d 回目）→ 読めないので Ack しない", md.Sequence.Stream, md.NumDelivered)
				return
			}
			left := takeStock()
			logf("在庫: 注文 id=%d（%d 回目）→ 在庫を引いた。残り %d", o.ID, md.NumDelivered, left)
			if o.ID == *crashAt && md.NumDelivered == 1 {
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

	case "dlq":
		// MaxDeliver に達すると、NATS はこの subject に知らせを出す（メッセージそのものは入っていない）
		subj := "$JS.EVENT.ADVISORY.CONSUMER.MAX_DELIVERIES.ORDERS.inventory"
		nc.Subscribe(subj, func(msg *nats.Msg) {
			var adv struct {
				StreamSeq  uint64 `json:"stream_seq"`
				Deliveries int    `json:"deliveries"`
			}
			json.Unmarshal(msg.Data, &adv)
			logf("DLQ 係: 知らせ %s", msg.Data)
			s, _ := js.Stream(ctx, "ORDERS")
			raw, err := s.GetMsg(ctx, adv.StreamSeq)
			if err != nil {
				logf("DLQ 係: 元の注文を取れない: %v", err)
				return
			}
			out := nats.NewMsg("dlq.orders")
			out.Data = raw.Data
			out.Header.Set("Orig-Stream-Seq", strconv.FormatUint(adv.StreamSeq, 10))
			out.Header.Set("Deliveries", strconv.Itoa(adv.Deliveries))
			if _, err := js.PublishMsg(ctx, out); err != nil {
				log.Fatal(err)
			}
			logf("DLQ 係: stream #%d の %q を DLQ に写した", adv.StreamSeq, raw.Data)
		})
		nc.Flush()
		time.Sleep(*dur)

	case "info":
		for _, name := range []string{"ORDERS", "DLQ"} {
			s, _ := js.Stream(ctx, name)
			fmt.Printf("stream %-6s %d 件\n", name, s.CachedInfo().State.Msgs)
		}
		ci, _ := js.Consumer(ctx, "ORDERS", "inventory")
		i := ci.CachedInfo()
		fmt.Printf("consumer inventory: 未配送 %d・Ack 待ち %d・再送待ち %d・Ack 済みの位置 #%d\n",
			i.NumPending, i.NumAckPending, i.NumRedelivered, i.AckFloor.Stream)
		b, _ := os.ReadFile(stockFile)
		fmt.Printf("在庫: %s\n", b)
	}
}

// 在庫を1つ引いて残りを返す
func takeStock() int {
	b, _ := os.ReadFile(stockFile)
	v, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	v--
	os.WriteFile(stockFile, []byte(strconv.Itoa(v)), 0o644)
	return v
}

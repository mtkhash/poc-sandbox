// ステップ1: Core NATS と JetStream の違い。
// (1) 購読者がいない時に送ったメッセージが、後から購読して届くか
// (2) 送る速さ（Core・JetStream の同期・JetStream の非同期）
package main

import (
	"context"
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const n = 1000

func main() {
	nc, err := nats.Connect(nats.DefaultURL)
	if err != nil {
		log.Fatal(err)
	}
	defer nc.Close()
	ctx := context.Background()
	js, _ := jetstream.New(nc)

	// 毎回まっさらな stream にする
	_ = js.DeleteStream(ctx, "ORDERS")
	if _, err := js.CreateStream(ctx, jetstream.StreamConfig{
		Name: "ORDERS", Subjects: []string{"orders.>"}, Storage: jetstream.FileStorage,
	}); err != nil {
		log.Fatal(err)
	}

	// (1-a) Core: 誰も購読していない時に送り、その後で購読する
	for i := 0; i < n; i++ {
		nc.Publish("core.orders", []byte(fmt.Sprint(i)))
	}
	nc.Flush()
	got := 0
	sub, _ := nc.Subscribe("core.orders", func(*nats.Msg) { got++ })
	time.Sleep(500 * time.Millisecond)
	sub.Unsubscribe()
	fmt.Printf("Core:      送った %d 件 → 後から購読して届いた %d 件\n", n, got)

	// (1-b) JetStream: 同じく先に送り、その後で consumer を作って読む
	for i := 0; i < n; i++ {
		if _, err := js.Publish(ctx, "orders.created", []byte(fmt.Sprint(i))); err != nil {
			log.Fatal(err)
		}
	}
	cons, _ := js.CreateConsumer(ctx, "ORDERS", jetstream.ConsumerConfig{AckPolicy: jetstream.AckExplicitPolicy})
	got = 0
	for got < n {
		batch, err := cons.Fetch(500, jetstream.FetchMaxWait(time.Second))
		if err != nil {
			break
		}
		cnt := 0
		for m := range batch.Messages() {
			m.Ack()
			cnt++
		}
		if cnt == 0 {
			break
		}
		got += cnt
	}
	fmt.Printf("JetStream: 送った %d 件 → 後から consumer で読めた %d 件\n", n, got)

	// (2) 送る速さ。3回測って中央値
	fmt.Println()
	bench("Core（返事を待たない）", 100000, func(k int) {
		for i := 0; i < k; i++ {
			nc.Publish("core.bench", []byte("x"))
		}
		nc.Flush()
	})
	bench("JetStream 同期（1件ずつ PubAck を待つ）", 10000, func(k int) {
		for i := 0; i < k; i++ {
			if _, err := js.Publish(ctx, "orders.bench", []byte("x")); err != nil {
				log.Fatal(err)
			}
		}
	})
	bench("JetStream 非同期（まとめて PubAck を待つ）", 100000, func(k int) {
		for i := 0; i < k; i++ {
			if _, err := js.PublishAsync("orders.bench", []byte("x")); err != nil {
				log.Fatal(err)
			}
		}
		<-js.PublishAsyncComplete()
	})
	info, _ := js.Stream(ctx, "ORDERS")
	fmt.Printf("\nstream ORDERS: %d 件・%d バイト\n", info.CachedInfo().State.Msgs, info.CachedInfo().State.Bytes)
}

func bench(name string, k int, f func(int)) {
	var ds []time.Duration
	for r := 0; r < 3; r++ {
		t := time.Now()
		f(k)
		ds = append(ds, time.Since(t))
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	d := ds[1]
	fmt.Printf("%-42s %6d 件 %8.1f ms  1件 %6.2f µs  %9.0f 件/秒\n",
		name, k, float64(d.Microseconds())/1000, float64(d.Nanoseconds())/float64(k)/1000, float64(k)/d.Seconds())
}

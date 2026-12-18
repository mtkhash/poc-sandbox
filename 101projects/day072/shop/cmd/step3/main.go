// ステップ3: 記録した checkout.session.completed を、注文を pending に戻してから N 通送り、発送した回数を数える。
// t は送る時に署名し直す（Stripe の送り直しと同じで、evt_ と本文は同じ・署名は新しい）
// cd shop && (set -a; . ../.env; set +a; go run ./cmd/step3 -n 10 [-seq])
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

func main() {
	n := flag.Int("n", 10, "送る数")
	seq := flag.Bool("seq", false, "1通ずつ順に送る（既定は同時）")
	newID := flag.Bool("newid", false, "送るたびに evt_ を変える（同じ注文についての別のイベント）")
	flag.Parse()
	secret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	raw, err := os.ReadFile("../logs/captured-checkout.session.completed.json")
	if err != nil {
		panic(err)
	}
	var c struct{ Body string }
	json.Unmarshal(raw, &c)
	var ev struct {
		ID   string
		Data struct{ Object struct{ ID string } }
	}
	json.Unmarshal([]byte(c.Body), &ev)
	sid := ev.Data.Object.ID

	ctx := context.Background()
	db, err := pgx.Connect(ctx, "postgres://app:app@127.0.0.1:5472/shop")
	if err != nil {
		panic(err)
	}
	db.Exec(ctx, `update orders set status='pending', shipped=0, paid_at=null where session_id=$1`, sid)
	db.Exec(ctx, `delete from processed_events where event_id like $1 || '%'`, ev.ID)

	var cnt atomic.Int64
	send := func() int {
		body := c.Body
		if *newID {
			body = strings.Replace(body, ev.ID, fmt.Sprintf("%s_%d", ev.ID, cnt.Add(1)), 1)
		}
		t := time.Now().Unix()
		m := hmac.New(sha256.New, []byte(secret))
		fmt.Fprintf(m, "%d.%s", t, body)
		req, _ := http.NewRequest("POST", "http://localhost:8072/webhook", bytes.NewReader([]byte(body)))
		req.Header.Set("Stripe-Signature", fmt.Sprintf("t=%d,v1=%s", t, hex.EncodeToString(m.Sum(nil))))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return -1
		}
		res.Body.Close()
		return res.StatusCode
	}
	codes := map[int]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < *n; i++ {
		if *seq {
			codes[send()]++
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			code := send()
			mu.Lock()
			codes[code]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	var st string
	var shipped int
	db.QueryRow(ctx, `select status, shipped from orders where session_id=$1`, sid).Scan(&st, &shipped)
	fmt.Printf("evt=%s 送った=%d 応答=%v → status=%s shipped=%d\n", ev.ID[:12]+"…", *n, codes, st, shipped)
}

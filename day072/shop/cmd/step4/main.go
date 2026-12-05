// ステップ4: Stripe の API に PaymentIntent の作成と確定を素の HTTP で送り、Idempotency-Key の効き方を見る。
// 最後に、この実行で作られた PaymentIntent を metadata[run] で数える。
// cd shop && (set -a; . ../.env; set +a; go run ./cmd/step4)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	key = os.Getenv("STRIPE_SECRET_KEY")
	run = fmt.Sprintf("r%d", time.Now().Unix())
)

type result struct {
	code     int
	replayed string
	pi       string
	errCode  string
	err      error
}

func (r result) String() string {
	if r.err != nil {
		return "通信の失敗: " + r.err.Error()
	}
	s := fmt.Sprintf("%d %s", r.code, r.pi)
	if r.replayed != "" {
		s += " replayed=" + r.replayed
	}
	if r.errCode != "" {
		s += " error=" + r.errCode
	}
	return s
}

func create(c string, idem string, amount int, pm string, timeout time.Duration) result {
	f := url.Values{
		"amount": {fmt.Sprint(amount)}, "currency": {"jpy"}, "confirm": {"true"},
		"payment_method": {pm},
		// 2026-11-18.endive では payment_method_types が廃止。リダイレクトの要らない払い方だけにする
		"automatic_payment_methods[enabled]": {"true"}, "automatic_payment_methods[allow_redirects]": {"never"},
		"metadata[run]": {run}, "metadata[case]": {c},
	}
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://api.stripe.com/v1/payment_intents", strings.NewReader(f.Encode()))
	req.SetBasicAuth(key, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if idem != "" {
		req.Header.Set("Idempotency-Key", idem)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return result{err: err}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var body struct {
		ID    string
		Error struct {
			Code, Type    string
			PaymentIntent struct{ ID string } `json:"payment_intent"`
		}
	}
	json.Unmarshal(b, &body)
	r := result{code: res.StatusCode, replayed: res.Header.Get("Idempotent-Replayed"), pi: body.ID}
	if body.Error.Type != "" {
		r.errCode = body.Error.Type + "/" + body.Error.Code
		r.pi = body.Error.PaymentIntent.ID
	}
	return r
}

func k(c string) string { return run + "-" + c }

func main() {
	const visa, declined = "pm_card_visa", "pm_card_chargeDeclined"

	fmt.Println("a キーなしで2回:")
	for i := 0; i < 2; i++ {
		fmt.Println("  ", create("a", "", 1200, visa, 0))
	}
	fmt.Println("b 同じキーで2回:")
	for i := 0; i < 2; i++ {
		fmt.Println("  ", create("b", k("b"), 1200, visa, 0))
	}
	fmt.Println("c 同じキーで金額を変える:")
	fmt.Println("   1200:", create("c", k("c"), 1200, visa, 0))
	fmt.Println("   1300:", create("c", k("c"), 1300, visa, 0))

	fmt.Println("d 1回目を 300ms で切り、3秒後に送り直す:")
	fmt.Println("   同じキー 1回目:", create("d", k("d"), 1200, visa, 300*time.Millisecond))
	time.Sleep(3 * time.Second)
	fmt.Println("   同じキー 送り直し:", create("d", k("d"), 1200, visa, 0))
	fmt.Println("   キーなし 1回目:", create("d2", "", 1200, visa, 300*time.Millisecond))
	time.Sleep(3 * time.Second)
	fmt.Println("   キーなし 送り直し:", create("d2", "", 1200, visa, 0))

	fmt.Println("e 同じキーで10通同時:")
	var wg sync.WaitGroup
	var mu sync.Mutex
	tally := map[string]int{}
	start := make(chan struct{})
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r := create("e", k("e"), 1200, visa, 0)
			mu.Lock()
			tally[r.String()]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	for s, n := range tally {
		fmt.Printf("   %d通: %s\n", n, s)
	}

	fmt.Println("f 拒否されるカードで1回目、同じキー・同じ中身で送り直す:")
	fmt.Println("   1回目:", create("f", k("f"), 1200, declined, 0))
	fmt.Println("   送り直し:", create("f", k("f"), 1200, declined, 0))
	fmt.Println("   同じキーで良いカードに変える:", create("f", k("f"), 1200, visa, 0))

	// この実行で作られた PaymentIntent を case ごとに数える
	time.Sleep(2 * time.Second)
	req, _ := http.NewRequest("GET", fmt.Sprintf("https://api.stripe.com/v1/payment_intents?limit=100&created[gte]=%d", time.Now().Add(-5*time.Minute).Unix()), nil)
	req.SetBasicAuth(key, "")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	var list struct {
		Data []struct {
			Status   string
			Metadata map[string]string
		}
	}
	json.NewDecoder(res.Body).Decode(&list)
	count := map[string][]string{}
	for _, p := range list.Data {
		if p.Metadata["run"] == run {
			count[p.Metadata["case"]] = append(count[p.Metadata["case"]], p.Status)
		}
	}
	fmt.Println("作られた PaymentIntent:")
	for _, c := range []string{"a", "b", "c", "d", "d2", "e", "f"} {
		fmt.Printf("   %-2s %d個 %v\n", c, len(count[c]), count[c])
	}
}

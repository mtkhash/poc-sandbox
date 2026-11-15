// day59 ステップ3: web の再起動の間、BFF 経由の SSE（edge の /api/events、Cookie 付き）を張り続け、切れたら Last-Event-ID 付きで張り直す。
// 別の1人（liker）が Go に直で SSE の人たちの投稿に、いいねを付けては外し続け、付けた分の知らせが全部届いたかを数える（step2 と同じ数え方）。
//
//	go run ./step3 -web http://localhost:8100 -go http://127.0.0.1:8101 -cookies cookies3.txt -dur 30s > out3/<cond>/sse.txt
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var base, web string

func login(name string) (string, error) {
	b, _ := json.Marshal(map[string]string{"name": name, "password": "load-password-day57-xyz"})
	r, err := http.Post(base+"/tokens", "application/json", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	var v struct{ AccessToken string }
	if r.StatusCode != 200 {
		return "", fmt.Errorf("login %s: %d", name, r.StatusCode)
	}
	err = json.NewDecoder(r.Body).Decode(&v)
	return v.AccessToken, err
}

func call(method, url, tok string) (int, []byte, error) {
	req, _ := http.NewRequest(method, url, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer r.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(r.Body)
	return r.StatusCode, buf.Bytes(), nil
}

type user struct {
	name, tok, post string
	cookie          string
	mu              sync.Mutex
	got             map[string]bool // 受けた知らせの id
	last            string
	expected        atomic.Int64 // 付けるのに成功した（2xx）回数 = 届くはずの知らせ
	uncertain       atomic.Int64 // 付ける・外すが失敗した（付いたか分からない）回数
	cuts            []cut
}

type cut struct {
	at     time.Time
	reason string
	gap    time.Duration // 切れてから、張り直しの ": connected" を受けるまで
	tries  int
}

var t0 = time.Now()

// stream は1回つなぎ、切れるまで読む。つながったら connected に知らせる
func (u *user) stream(ctx context.Context, connected func()) string {
	req, _ := http.NewRequestWithContext(ctx, "GET", web+"/api/events", nil)
	req.Header.Set("Cookie", u.cookie)
	req.Header.Set("Accept", "text/event-stream")
	u.mu.Lock()
	if u.last != "" {
		req.Header.Set("Last-Event-ID", u.last)
	}
	u.mu.Unlock()
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return "dial: " + short(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Sprintf("status %d", r.StatusCode)
	}
	sc := bufio.NewScanner(r.Body)
	var id, ev string
	for sc.Scan() {
		l := sc.Text()
		switch {
		case l == ": connected":
			connected()
		case strings.HasPrefix(l, "id: "):
			id = l[4:]
		case strings.HasPrefix(l, "event: "):
			ev = l[7:]
		case l == "":
			if id != "" {
				u.mu.Lock()
				u.last = id
				if ev == "like" {
					u.got[id] = true
				}
				u.mu.Unlock()
			}
			id, ev = "", ""
		}
	}
	if ctx.Err() != nil {
		return "end"
	}
	if err := sc.Err(); err != nil {
		return "read: " + short(err)
	}
	return "eof"
}

func short(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		return s[i+2:]
	}
	return s
}

func (u *user) run(ctx context.Context, ready *sync.WaitGroup) {
	first := true
	var down time.Time
	tries := 0
	var pending *cut
	for ctx.Err() == nil {
		reason := u.stream(ctx, func() {
			if first {
				first = false
				ready.Done()
			}
			if pending != nil {
				pending.gap = time.Since(down)
				pending.tries = tries
				u.mu.Lock()
				u.cuts = append(u.cuts, *pending)
				u.mu.Unlock()
				pending = nil
			}
		})
		if ctx.Err() != nil {
			break
		}
		if pending == nil {
			down = time.Now()
			pending = &cut{at: down, reason: reason}
			tries = 0
		}
		tries++
		time.Sleep(100 * time.Millisecond)
	}
}

func main() {
	flag.StringVar(&base, "go", "http://127.0.0.1:8101", "Go の入口（いいねと投稿の ID を引く）")
	flag.StringVar(&web, "web", "http://localhost:8100", "画面の入口（edge）")
	cookies := flag.String("cookies", "cookies3.txt", "名前<TAB>Cookie の行")
	n := flag.Int("users", 50, "SSE を張る人数")
	dur := flag.Duration("dur", 30*time.Second, "いいねを送り続ける長さ")
	flag.Parse()

	raw, err := os.ReadFile(*cookies)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	liker, err := login("load0100")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var users []*user
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if len(users) == *n {
			break
		}
		name, cookie, _ := strings.Cut(l, "\t")
		_, body, err := call("GET", base+"/users/"+name+"/posts?limit=1", liker)
		var page struct{ Items []struct{ ID string } }
		if err != nil || json.Unmarshal(body, &page) != nil || len(page.Items) == 0 {
			fmt.Fprintln(os.Stderr, "posts", name, err, string(body))
			os.Exit(1)
		}
		users = append(users, &user{name: name, cookie: cookie, post: page.Items[0].ID, got: map[string]bool{}})
	}
	for _, u := range users { // 前の回の分を外しておく
		call("DELETE", base+"/posts/"+u.post+"/like", liker)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var ready sync.WaitGroup
	ready.Add(len(users))
	var done sync.WaitGroup
	for _, u := range users {
		done.Add(1)
		go func() { defer done.Done(); u.run(ctx, &ready) }()
	}
	ready.Wait()
	fmt.Fprintf(os.Stderr, "sse ready %d at %.3fs\n", len(users), time.Since(t0).Seconds())
	t0 = time.Now() // ここからの秒を記録する（step2.sh が k6 と同じ時に始める）
	fmt.Println("start_ms", t0.UnixMilli())

	// いいねを付けては外す。5本で手分けし、1人ずつ順に回る
	var likeFail atomic.Int64
	var lk sync.WaitGroup
	stopAt := time.Now().Add(*dur)
	for w := 0; w < 5; w++ {
		lk.Add(1)
		go func() {
			defer lk.Done()
			for i := w; time.Now().Before(stopAt); i = (i + 5) % len(users) {
				u := users[i]
				st, _, err := call("PUT", base+"/posts/"+u.post+"/like", liker)
				if err == nil && st/100 == 2 {
					u.expected.Add(1)
				} else {
					u.uncertain.Add(1)
					likeFail.Add(1)
					fmt.Printf("likefail %.3f PUT %d %v\n", time.Since(t0).Seconds(), st, err)
				}
				st, _, err = call("DELETE", base+"/posts/"+u.post+"/like", liker)
				if err != nil || st/100 != 2 {
					u.uncertain.Add(1)
					likeFail.Add(1)
					fmt.Printf("likefail %.3f DELETE %d %v\n", time.Since(t0).Seconds(), st, err)
				}
			}
		}()
	}
	lk.Wait()
	time.Sleep(3 * time.Second) // 張り直しと出し直しを待つ
	cancel()
	done.Wait()

	var exp, got, miss, extra, cuts int64
	reasons := map[string]int{}
	var gaps []time.Duration
	for _, u := range users {
		e, g := u.expected.Load(), int64(len(u.got))
		exp += e
		got += g
		if g < e {
			miss += e - g
			fmt.Printf("miss %s expected=%d got=%d uncertain=%d\n", u.name, e, g, u.uncertain.Load())
		} else if g > e {
			extra += g - e
		}
		for _, c := range u.cuts {
			cuts++
			reasons[c.reason]++
			gaps = append(gaps, c.gap)
			fmt.Printf("cut %s at=%.3f reason=%q gap=%dms tries=%d\n", u.name, c.at.Sub(t0).Seconds(), c.reason, c.gap.Milliseconds(), c.tries)
		}
	}
	var maxGap, sum time.Duration
	for _, g := range gaps {
		sum += g
		maxGap = max(maxGap, g)
	}
	avg := time.Duration(0)
	if len(gaps) > 0 {
		avg = sum / time.Duration(len(gaps))
	}
	fmt.Printf("SUMMARY users=%d likes_ok=%d like_fail=%d notices_got=%d missing=%d extra=%d cuts=%d gap_avg=%dms gap_max=%dms reasons=%v\n",
		len(users), exp, likeFail.Load(), got, miss, extra, cuts, avg.Milliseconds(), maxGap.Milliseconds(), reasons)
}

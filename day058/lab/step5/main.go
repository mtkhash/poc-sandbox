// day58 ステップ5: ほかの人のタイムラインの読み取りを毎秒 rate 回流し、5 秒ごとに件数・失敗・p50・p99 を出す。
// 同時に、writer が 2 秒ごとに投稿し、follower のタイムラインに出るまでの時間を測る（ほかの人の投稿が届く遅れ）
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"
)

var (
	goURL    = flag.String("go", "http://127.0.0.1:8101", "Go の API")
	rate     = flag.Int("rate", 200, "ほかの人の読み取り（回/秒）")
	dur      = flag.Duration("dur", 40*time.Second, "流す時間")
	users    = flag.Int("users", 50, "読む人の数（load0002〜）")
	writer   = flag.String("writer", "load0001", "書く人")
	follower = flag.String("follower", "load0004", "writer をフォローしている人")
	timeout  = flag.Duration("timeout", 10*time.Second, "1回の待ちの上限")
	label    = flag.String("label", "", "出力の頭に付ける名前")
)

var client = &http.Client{}

func do(method, path, token string, body any, out any) (int, error) {
	var b bytes.Buffer
	if body != nil {
		json.NewEncoder(&b).Encode(body)
	}
	req, _ := http.NewRequest(method, *goURL+path, &b)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	} else {
		var sink bytes.Buffer
		sink.ReadFrom(res.Body)
	}
	return res.StatusCode, nil
}

func login(name string) string {
	var tok struct{ AccessToken string }
	if c, err := do("POST", "/tokens", "", map[string]string{"name": name, "password": "load-password-day57-xyz"}, &tok); err != nil || c != 200 {
		fmt.Fprintln(os.Stderr, "login", name, c, err)
		os.Exit(1)
	}
	return tok.AccessToken
}

type rec struct {
	at  time.Duration // 始めてから
	ms  float64
	ok  bool
	err string
}

func pct(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[min(len(s)-1, int(float64(len(s))*p))]
}

func main() {
	flag.Parse()
	client.Timeout = *timeout
	var tokens []string
	for i := 2; i < 2+*users; i++ {
		tokens = append(tokens, login(fmt.Sprintf("load%04d", i)))
	}
	wtok, ftok := login(*writer), login(*follower)

	start := time.Now()
	var mu sync.Mutex
	var recs []rec
	var wg sync.WaitGroup
	// ほかの人の読み取り（開いたモデル。返事を待たずに次を出す）
	go func() {
		tick := time.NewTicker(time.Second / time.Duration(*rate))
		defer tick.Stop()
		for range tick.C {
			if time.Since(start) >= *dur {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				t0 := time.Now()
				c, err := do("GET", "/timeline", tokens[rand.IntN(len(tokens))], nil, nil)
				r := rec{at: t0.Sub(start), ms: float64(time.Since(t0).Microseconds()) / 1000, ok: err == nil && c == 200}
				if err != nil {
					r.err = "時間切れ・接続"
				} else if c != 200 {
					r.err = fmt.Sprint(c)
				}
				mu.Lock()
				recs = append(recs, r)
				mu.Unlock()
			}()
		}
	}()
	// ほかの人の投稿が届く遅れ（2 秒ごとに1件。前の1件が見えるか 20 秒たってから次へ）
	type probe struct {
		at    time.Duration
		delay string
	}
	var probes []probe
	for time.Since(start) < *dur {
		t := time.Since(start)
		var p struct{ ID string }
		c, err := do("POST", "/posts", wtok, map[string]string{"body": fmt.Sprintf("day58 step5 %d", t.Milliseconds())}, &p)
		if err != nil || c != 201 {
			probes = append(probes, probe{t, fmt.Sprintf("投稿 %d %v", c, err)})
			time.Sleep(2 * time.Second)
			continue
		}
		t1 := time.Now()
		seen := "20s 超え"
		for time.Since(t1) < 20*time.Second {
			var tl struct{ Items []struct{ ID string } }
			if c, err := do("GET", "/timeline", ftok, nil, &tl); err == nil && c == 200 && slices.ContainsFunc(tl.Items, func(x struct{ ID string }) bool { return x.ID == p.ID }) {
				seen = fmt.Sprintf("%.0fms", float64(time.Since(t1).Microseconds())/1000)
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		probes = append(probes, probe{t, seen})
		time.Sleep(time.Until(t1.Add(2 * time.Second)))
	}
	wg.Wait()

	for b := time.Duration(0); b < *dur; b += 5 * time.Second {
		var ms []float64
		fails := map[string]int{}
		n := 0
		for _, r := range recs {
			if r.at >= b && r.at < b+5*time.Second {
				n++
				ms = append(ms, r.ms)
				if !r.ok {
					fails[r.err]++
				}
			}
		}
		var ps []string
		for _, p := range probes {
			if p.at >= b && p.at < b+5*time.Second {
				ps = append(ps, p.delay)
			}
		}
		fmt.Printf("%s\t%2d〜%2ds\tn=%d\t失敗=%v\tp50=%.1fms\tp99=%.1fms\t届くまで=%v\n", *label, int(b.Seconds()), int((b + 5*time.Second).Seconds()), n, fails, pct(ms, .5), pct(ms, .99), ps)
	}
}

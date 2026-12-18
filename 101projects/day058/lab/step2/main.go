// day58 ステップ2: Go に直で POST /posts → すぐ GET /timeline。自分の投稿が先頭にあるかを数える。
// 見えなければ、見えるまで読み直し、POST の応答を受け取ってから見えるまでの時間を取る
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"time"
)

var (
	goURL = flag.String("go", "http://127.0.0.1:8101", "Go の API")
	name  = flag.String("name", "load0001", "ログインする人")
	n     = flag.Int("n", 500, "回数")
	label = flag.String("label", "", "出力の頭に付ける名前")
	every = flag.Duration("every", 0, "1回ごとの間隔（0 なら続けて。day58 ステップ3）")
)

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
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode, nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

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
	var tok struct{ AccessToken string }
	if c, err := do("POST", "/tokens", "", map[string]string{"name": *name, "password": "load-password-day57-xyz"}, &tok); err != nil || c != 200 {
		fmt.Fprintln(os.Stderr, "login", c, err)
		os.Exit(1)
	}
	var stale, failed int
	var post, gap, visible []float64 // POST の時間、POST の応答から最初の GET の応答まで、見えなかった回の見えるまで
	start := time.Now()
	for i := range *n {
		if *every > 0 {
			time.Sleep(time.Until(start.Add(time.Duration(i) * *every)))
		}
		var p struct{ ID string }
		t0 := time.Now()
		c, err := do("POST", "/posts", tok.AccessToken, map[string]string{"body": fmt.Sprintf("day58 step2 %d", i)}, &p)
		if err != nil {
			fmt.Fprintln(os.Stderr, "post", err)
			os.Exit(1)
		}
		if c != 201 { // 書けたが、応答のための読み直し（replica）で見つからなかった時は 500（day58 ステップ2）
			failed++
			continue
		}
		t1 := time.Now()
		post = append(post, ms(t1.Sub(t0)))
		for try := 0; ; try++ {
			var tl struct{ Items []struct{ ID string } }
			do("GET", "/timeline", tok.AccessToken, nil, &tl)
			ok := len(tl.Items) > 0 && tl.Items[0].ID == p.ID
			if try == 0 {
				gap = append(gap, ms(time.Since(t1)))
				if ok {
					break
				}
				stale++
			}
			if ok {
				visible = append(visible, ms(time.Since(t1)))
				break
			}
			if try > 2000 {
				fmt.Fprintln(os.Stderr, "見えないまま", p.ID)
				break
			}
		}
	}
	ok := *n - failed
	fmt.Printf("%s n=%d POST の 500=%d 見えない=%d/%d (%.1f%%) POST p50=%.2fms 次のGETまで p50=%.2fms 見えるまで p50=%.2fms max=%.2fms\n",
		*label, *n, failed, stale, ok, 100*float64(stale)/float64(max(ok, 1)), pct(post, .5), pct(gap, .5), pct(visible, .5), pct(visible, 1))
}

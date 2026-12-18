// アクセスログ（nginx の combined ＋ 末尾に応答時間の秒）を決まった乱数で作る。
// 同じ -n・-seed なら毎回同じ中身になり、Rust 版と Go 版の結果を突き合わせられる。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"time"
)

var templates = []struct {
	method, path string
	ids          int     // 0 なら ID なし。ある時は /path/<1..ids>
	weight       int     // 出る割合
	latency      float64 // 応答時間の中央値（秒）
}{
	{"GET", "/", 0, 30, 0.005},
	{"GET", "/api/timeline", 0, 25, 0.040},
	{"GET", "/api/posts/", 20000, 20, 0.015},
	{"GET", "/api/users/", 5000, 10, 0.012},
	{"POST", "/api/posts", 0, 5, 0.060},
	{"POST", "/api/login", 0, 3, 0.200},
	{"GET", "/static/app.js", 0, 4, 0.002},
	{"DELETE", "/api/posts/", 20000, 1, 0.030},
	{"GET", "/healthz", 0, 2, 0.001},
}

var agents = []string{
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0 Safari/537.36",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.6 Mobile/15E148 Safari/604.1",
	"curl/8.7.1",
	"Go-http-client/1.1",
}

func main() {
	n := flag.Int("n", 5_000_000, "行数")
	seed := flag.Uint64("seed", 40, "乱数の種")
	broken := flag.Float64("broken", 0, "壊れた行の割合（0〜1）")
	flag.Parse()

	r := rand.New(rand.NewPCG(*seed, 0))
	total := 0
	for _, t := range templates {
		total += t.weight
	}
	w := bufio.NewWriterSize(os.Stdout, 1<<20)
	defer w.Flush()

	t0 := time.Date(2026, 10, 29, 0, 0, 0, 0, time.FixedZone("JST", 9*3600))
	for i := 0; i < *n; i++ {
		ts := t0.Add(time.Duration(i) * 17 * time.Millisecond).Format("02/Jan/2006:15:04:05 -0700")
		if *broken > 0 && r.Float64() < *broken {
			fmt.Fprintf(w, "%d.%d.%d.%d - - [%s] \"GET /api/tim\n", r.IntN(256), r.IntN(256), r.IntN(256), r.IntN(256), ts)
			continue
		}
		k := r.IntN(total)
		t := templates[0]
		for _, c := range templates {
			if k < c.weight {
				t = c
				break
			}
			k -= c.weight
		}
		path := t.path
		if t.ids > 0 {
			path = fmt.Sprintf("%s%d", t.path, 1+r.IntN(t.ids))
		}
		status := 200
		switch x := r.IntN(1000); {
		case x < 5:
			status = 500
		case x < 30:
			status = 404
		case t.method == "POST" && x < 60:
			status = 400
		case t.method == "POST":
			status = 201
		}
		// 応答時間は対数正規分布（ほとんど速く、まれに遅い）
		lat := t.latency * math.Exp(r.NormFloat64()*0.8)
		fmt.Fprintf(w, "%d.%d.%d.%d - - [%s] \"%s %s HTTP/1.1\" %d %d \"-\" \"%s\" %.3f\n",
			10+r.IntN(200), r.IntN(256), r.IntN(256), r.IntN(256), ts,
			t.method, path, status, 100+r.IntN(20000), agents[r.IntN(len(agents))], lat)
	}
}

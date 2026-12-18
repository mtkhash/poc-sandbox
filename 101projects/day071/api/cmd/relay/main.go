// relay は、1リクエストごとに DELAY（既定 50ms）遅らせて :8071 へ渡す中継（day71 ステップ4。day70 の step4.mjs の中継と同じ役）。
// 回線の往復の代わり。OPTIONS（プリフライト）も同じだけ遅らせる。ストリームはすぐ流す（FlushInterval -1）。
// ブラウザのプリフライトは Playwright の request のイベントに出ないので、ここでメソッドごとに数える（GET /__count で返して0に戻す）
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync"
	"time"
)

func main() {
	d := 50 * time.Millisecond
	if v := os.Getenv("DELAY"); v != "" {
		var err error
		if d, err = time.ParseDuration(v); err != nil {
			log.Fatal(err)
		}
	}
	target, _ := url.Parse("http://127.0.0.1:8071")
	rp := httputil.NewSingleHostReverseProxy(target)
	rp.FlushInterval = -1
	log.Printf("relay :8171 -> :8071, delay %s", d)
	var mu sync.Mutex
	count := map[string]int{}
	log.Fatal(http.ListenAndServe("127.0.0.1:8171", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__count" {
			mu.Lock()
			_ = json.NewEncoder(w).Encode(count)
			count = map[string]int{}
			mu.Unlock()
			return
		}
		mu.Lock()
		count[r.Method]++
		mu.Unlock()
		time.Sleep(d)
		rp.ServeHTTP(w, r)
	})))
}

// サーバーへ順に n 回 GET する。-new で毎回接続を作り直す（day45 ステップ1）
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"
)

func main() {
	n := flag.Int("n", 1000, "回数")
	newConn := flag.Bool("new", false, "毎回接続を作り直す")
	flag.Parse()
	c := &http.Client{Transport: &http.Transport{DisableKeepAlives: *newConn}}
	start := time.Now()
	for i := 0; i < *n; i++ {
		resp, err := c.Get("http://127.0.0.1:8080/")
		if err != nil {
			panic(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	el := time.Since(start)
	fmt.Printf("%d回 %v（1回 %.1f µs）\n", *n, el.Round(time.Millisecond), float64(el.Microseconds())/float64(*n))
}

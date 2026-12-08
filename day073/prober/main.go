// day73 ステップ3: 米国東部に置く「測る係」。GET /probe?url=...&n=10 で、毎回新しい接続で叩き、
// 最初のバイトまで（TTFB）を返す。渡された URL を叩く口なので、Cloud Run の認証の内側だけに置く。
package main

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptrace"
	"os"
	"strconv"
	"time"
)

type result struct {
	TTFB      int64  `json:"ttfb"`
	TLS       int64  `json:"tls"`
	Placement string `json:"placement,omitempty"`
	Body      string `json:"body"`
}

func probe(url string) (result, error) {
	var r result
	var start, tlsStart time.Time
	tr := &http.Transport{DisableKeepAlives: true}
	trace := &httptrace.ClientTrace{
		TLSHandshakeStart:    func() { tlsStart = time.Now() },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { r.TLS = time.Since(tlsStart).Milliseconds() },
		GotFirstResponseByte: func() { r.TTFB = time.Since(start).Milliseconds() },
	}
	req, _ := http.NewRequest("GET", url, nil)
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	start = time.Now()
	res, err := tr.RoundTrip(req)
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
	r.Body = string(b)
	r.Placement = res.Header.Get("cf-placement")
	return r, nil
}

func main() {
	http.HandleFunc("GET /probe", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		out := []any{}
		for i := 0; i < max(n, 1); i++ {
			res, err := probe(r.URL.Query().Get("url"))
			if err != nil {
				out = append(out, map[string]string{"error": err.Error()})
				continue
			}
			out = append(out, res)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"from": os.Getenv("REGION"), "results": out})
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

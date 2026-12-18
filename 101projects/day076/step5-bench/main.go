// day76 ステップ5 D: Go の内部の API を、順に N 回呼んで遅れを測る（compose のネットワークの中から）。
// 使い方: bench -mode none|token|mtls|mtls-new -url http://api:8080/__bench [-jwt 利用者の JWT] [-n 2000]
//
//	token    は要求ごとにサービス用のトークンを HMAC で作って付ける（BFF と同じ形）
//	mtls     はクライアント証明書で TLS（keep-alive で接続を使い回す）
//	mtls-new は要求ごとに接続し直す（毎回、TLS の握手をする）
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"time"
)

func serviceToken(key []byte) string {
	b := func(v any) string { j, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(j) }
	iat := time.Now().Unix()
	s := b(map[string]string{"alg": "HS256", "typ": "JWT"}) + "." + b(map[string]any{"sub": "sns-web", "aud": "sns-api", "iat": iat, "exp": iat + 60})
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return s + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func main() {
	mode := flag.String("mode", "none", "")
	url := flag.String("url", "", "")
	jwt := flag.String("jwt", "", "")
	n := flag.Int("n", 2000, "")
	certs := flag.String("certs", "/certs", "")
	flag.Parse()
	tr := &http.Transport{MaxIdleConnsPerHost: 1}
	if *mode == "mtls" || *mode == "mtls-new" {
		ca, _ := os.ReadFile(*certs + "/ca.crt")
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(ca)
		cert, err := tls.LoadX509KeyPair(*certs+"/client.crt", *certs+"/client.key")
		if err != nil {
			panic(err)
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{cert}, ServerName: "api"}
		tr.DisableKeepAlives = *mode == "mtls-new"
	}
	c := &http.Client{Transport: tr}
	key := []byte(os.Getenv("SERVICE_TOKEN_KEY"))
	codes := map[int]int{}
	ds := make([]time.Duration, 0, *n)
	for i := 0; i < *n+100; i++ { // 最初の 100 回は温め（数えない）
		req, _ := http.NewRequest("GET", *url, nil)
		if *jwt != "" {
			req.Header.Set("Authorization", "Bearer "+*jwt)
		}
		t := time.Now()
		if *mode == "token" {
			req.Header.Set("X-Service-Token", serviceToken(key))
		}
		res, err := c.Do(req)
		if err != nil {
			panic(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		d := time.Since(t)
		if i >= 100 {
			ds = append(ds, d)
			codes[res.StatusCode]++
		}
	}
	slices.Sort(ds)
	var sum time.Duration
	for _, d := range ds {
		sum += d
	}
	p := func(q float64) float64 { return float64(ds[int(q*float64(len(ds)-1))].Microseconds()) / 1000 }
	fmt.Printf("| %s | %s | %d | %.3f | %.3f | %.3f | %.3f | %v |\n", *mode, *url, len(ds),
		float64(sum.Microseconds())/float64(len(ds))/1000, p(0.5), p(0.95), p(0.99), codes)
}

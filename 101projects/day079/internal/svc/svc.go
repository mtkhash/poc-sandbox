// Package svc は、3つのサービスとモノリス版が共通で使う小さな部品（DB の接続・JSON・起動・時間の記録）。
package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool は DATABASE_URL の DB につなぐ。起動の直後は DB がまだ受けないことがあるので、少し待つ。
func Pool(ctx context.Context) *pgxpool.Pool {
	url := os.Getenv("DATABASE_URL")
	for i := 0; ; i++ {
		cfg, err := poolConfig(url)
		if err != nil {
			log.Fatalf("db: %v", err)
		}
		p, err := pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
			if err = p.Ping(ctx); err == nil {
				return p
			}
			p.Close()
		}
		if i == 30 {
			log.Fatalf("db: %v", err)
		}
		time.Sleep(time.Second)
	}
}

// Serve は ADDR（既定 :8080）で受ける。
func Serve(h http.Handler) {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("listen %s", addr)
	// HTTP/1.1 に加えて、TLS なしの HTTP/2（h2c）も受ける。gRPC は HTTP/2 が要る（day79 ステップ6）。
	// REST の呼び手（order の http.Transport の既定）は HTTP/1.1 のままなので、REST の動きは変わらない
	p := new(http.Protocols)
	p.SetHTTP1(true)
	p.SetUnencryptedHTTP2(true)
	log.Fatal((&http.Server{Addr: addr, Handler: h, Protocols: p}).ListenAndServe())
}

func ReadJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func WriteJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func Error(w http.ResponseWriter, code int, msg string) {
	WriteJSON(w, code, map[string]string{"error": msg})
}

// Timing は Server-Timing ヘッダーの部品を溜める（名前;dur=ミリ秒）。
type Timing []string

func (t *Timing) Add(name string, d time.Duration) {
	*t = append(*t, fmt.Sprintf("%s;dur=%.3f", name, float64(d.Microseconds())/1000))
}

func (t Timing) Set(w http.ResponseWriter) {
	if len(t) > 0 {
		w.Header().Set("Server-Timing", strings.Join(t, ", "))
	}
}

// AppDur は、相手の応答の Server-Timing から app の時間を取り出す（なければ -1）。
func AppDur(h http.Header) time.Duration {
	for _, part := range strings.Split(h.Get("Server-Timing"), ",") {
		part = strings.TrimSpace(part)
		if v, ok := strings.CutPrefix(part, "app;dur="); ok {
			var ms float64
			if _, err := fmt.Sscanf(v, "%g", &ms); err == nil {
				return time.Duration(ms * float64(time.Millisecond))
			}
		}
	}
	return -1
}

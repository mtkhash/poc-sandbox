// day73: Worker（../worker/src/index.ts）と同じ口を持つ Cloud Run のサービス。
// インスタンスの ID と「このインスタンスで何回目か」を返し、冷えた起動（ステップ2）を見分ける。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// version はビルドの時に -ldflags "-X main.version=vN" で焼き込む（ステップ1で毎回ビルドし直すため）
var version = "dev"

var (
	instanceID = newID()
	started    = time.Now()
	hits       atomic.Int64
)

func newID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// spin はステップ5の計算（worker/src/index.ts の spin と同じ式）
func spin(n int) uint32 {
	x := uint32(2166136261)
	for i := 0; i < n; i++ {
		x = (x ^ uint32(i&0xff)) * 16777619
	}
	return x
}

func main() {
	http.HandleFunc("GET /cpu", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		t := time.Now()
		x := spin(n)
		json.NewEncoder(w).Encode(map[string]any{"n": n, "x": x, "ms": time.Since(t).Milliseconds()})
	})
	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		// ?hold=ms だけ待ってから返す（ステップ2: concurrency 1 で同時に送り、新しい台を起こさせるため）
		if ms, err := strconv.Atoi(r.URL.Query().Get("hold")); err == nil && ms > 0 {
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"runtime":  "cloudrun",
			"version":  version,
			"where":    os.Getenv("REGION"),
			"instance": instanceID,
			"hits":     n,
			"uptimeMs": time.Since(started).Milliseconds(),
		})
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("listen :%s（起動から %v）", port, time.Since(started))
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

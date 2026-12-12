// bench は、注文を1件ずつ順に投げて、1件の時間を数える。
// 先に -warmup 件を捨て、-n 件の p50・p95・p99・平均と、Server-Timing の各項目の p50 を出す。
// -rate を付けると開いたモデル（day79 ステップ4）: 前の答えを待たずに、毎秒 -rate 件を -duration の間、時刻どおりに投げる。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:17901/orders", "注文の URL")
	n := flag.Int("n", 1000, "数える件数")
	warmup := flag.Int("warmup", 100, "捨てる件数")
	rate := flag.Int("rate", 0, "開いたモデルの毎秒の件数（0 なら1件ずつ順に）")
	duration := flag.Duration("duration", 30*time.Second, "開いたモデルで投げ続ける時間")
	flag.Parse()
	if *rate > 0 {
		open(*url, *rate, *duration)
		return
	}

	client := &http.Client{}
	body := []byte(`{"sku":"SKU-1","qty":1,"amount":1200}`)
	var lat []float64
	parts := map[string][]float64{}
	fails := 0
	for i := 0; i < *warmup+*n; i++ {
		start := time.Now()
		resp, err := client.Post(*url, "application/json", bytes.NewReader(body))
		if err != nil {
			log.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		ms := float64(time.Since(start).Microseconds()) / 1000
		if i < *warmup {
			continue
		}
		if resp.StatusCode != 201 {
			fails++
		}
		lat = append(lat, ms)
		for _, p := range strings.Split(resp.Header.Get("Server-Timing"), ",") {
			name, v, ok := strings.Cut(strings.TrimSpace(p), ";dur=")
			if !ok {
				continue
			}
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				parts[name] = append(parts[name], f)
			}
		}
	}
	sum := 0.0
	for _, v := range lat {
		sum += v
	}
	fmt.Printf("url=%s n=%d fails=%d\n", *url, len(lat), fails)
	fmt.Printf("total  p50=%.3f p95=%.3f p99=%.3f mean=%.3f (ms)\n", pct(lat, 50), pct(lat, 95), pct(lat, 99), sum/float64(len(lat)))
	names := make([]string, 0, len(parts))
	for k := range parts {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Printf("  %-8s p50=%.3f p95=%.3f\n", k, pct(parts[k], 50), pct(parts[k], 95))
	}
}

func pct(v []float64, p float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	i := int(float64(len(s)-1) * p / 100)
	return s[i]
}

// open は、毎秒 rate 件を d の間、答えを待たずに投げる。答えの時間・状態コードを集める。
// 待ちの長さは order の動きだけを見たいので、こちらの上限は 10 秒と長めにする。
func open(url string, rate int, d time.Duration) {
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 1000}}
	body := []byte(`{"sku":"SKU-1","qty":1,"amount":1200}`)
	var mu sync.Mutex
	var lat []float64
	codes := map[int]int{}
	var wg sync.WaitGroup
	total := int(d.Seconds()) * rate
	interval := time.Second / time.Duration(rate)
	start := time.Now()
	for i := 0; i < total; i++ {
		time.Sleep(time.Until(start.Add(time.Duration(i) * interval)))
		wg.Add(1)
		go func() {
			defer wg.Done()
			t0 := time.Now()
			code := 0
			resp, err := client.Post(url, "application/json", bytes.NewReader(body))
			if err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				code = resp.StatusCode
			}
			ms := float64(time.Since(t0).Microseconds()) / 1000
			mu.Lock()
			lat = append(lat, ms)
			codes[code]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	fmt.Printf("url=%s rate=%d n=%d codes=%v\n", url, rate, len(lat), codes)
	fmt.Printf("total  p50=%.3f p95=%.3f p99=%.3f max=%.3f (ms)\n", pct(lat, 50), pct(lat, 95), pct(lat, 99), pct(lat, 100))
}

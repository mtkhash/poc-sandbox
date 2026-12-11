// bench は、注文を1件ずつ順に投げて、1件の時間を数える。
// 先に -warmup 件を捨て、-n 件の p50・p95・p99・平均と、Server-Timing の各項目の p50 を出す。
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
	"time"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:17901/orders", "注文の URL")
	n := flag.Int("n", 1000, "数える件数")
	warmup := flag.Int("warmup", 100, "捨てる件数")
	flag.Parse()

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

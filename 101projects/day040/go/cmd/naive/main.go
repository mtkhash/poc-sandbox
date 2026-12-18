// ステップ2: 素直に書いた版。Rust の naive.rs と同じ出力にする。
package main

import (
	"bufio"
	"cmp"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

type stat struct {
	count       uint64
	latenciesMs []uint32
}

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(f)

	var total uint64
	byStatus := map[string]uint64{}
	byPath := map[string]*stat{}

	for sc.Scan() {
		line := sc.Text() // 1行ごとに新しい string
		parts := strings.Split(line, `"`)
		request := strings.Split(parts[1], " ")
		status := strings.Fields(parts[2])[0]
		secs, err := strconv.ParseFloat(strings.TrimSpace(parts[6]), 64)
		if err != nil {
			panic(err)
		}

		total++
		byStatus[status]++
		st := byPath[request[1]]
		if st == nil {
			st = &stat{}
			byPath[request[1]] = st
		}
		st.count++
		st.latenciesMs = append(st.latenciesMs, uint32(math.Round(secs*1000)))
	}
	if err := sc.Err(); err != nil {
		panic(err)
	}
	printReport(total, byStatus, byPath)
	if os.Getenv("COUNT") != "" {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		fmt.Fprintf(os.Stderr, "allocs %d gc %d\n", m.Mallocs, m.NumGC)
	}
}

func percentile(sorted []uint32, p float64) uint32 {
	rank := int(math.Ceil(p * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}

func printReport(total uint64, byStatus map[string]uint64, byPath map[string]*stat) {
	fmt.Printf("lines %d\n", total)
	for _, s := range slices.Sorted(func(yield func(string) bool) {
		for k := range byStatus {
			if !yield(k) {
				return
			}
		}
	}) {
		fmt.Printf("status %s %d\n", s, byStatus[s])
	}
	fmt.Printf("paths %d\n", len(byPath))
	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	slices.SortFunc(paths, func(a, b string) int {
		if c := cmp.Compare(byPath[b].count, byPath[a].count); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	for _, p := range paths[:min(10, len(paths))] {
		l := byPath[p].latenciesMs
		slices.Sort(l)
		fmt.Printf("path %s %d p50=%dms p95=%dms p99=%dms\n", p, byPath[p].count,
			percentile(l, 0.50), percentile(l, 0.95), percentile(l, 0.99))
	}
}

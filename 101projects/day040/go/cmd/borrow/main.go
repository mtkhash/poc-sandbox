// ステップ3: Rust の borrow.rs と同じ工夫をした版。Scanner のバッファを []byte のまま使い、
// マップは m[string(b)] で引く（引くだけならコンパイラがコピーを省く）。新しいキーの時だけ string にする。
package main

import (
	"bufio"
	"bytes"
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

// parse は line の中を指す path を返す。line は次の Scan で書き換わる
func parse(line []byte) (path []byte, status int, ms uint32, ok bool) {
	q1 := bytes.IndexByte(line, '"')
	if q1 < 0 {
		return
	}
	rest := line[q1+1:]
	q2 := bytes.IndexByte(rest, '"')
	if q2 < 0 {
		return
	}
	req := rest[:q2]
	sp := bytes.IndexByte(req, ' ')
	if sp < 0 {
		return
	}
	path = req[sp+1:]
	if sp2 := bytes.IndexByte(path, ' '); sp2 >= 0 {
		path = path[:sp2]
	}
	mid := bytes.TrimLeft(rest[q2+1:], " ")
	sp = bytes.IndexByte(mid, ' ')
	if sp < 0 {
		return
	}
	s, err := strconv.Atoi(string(mid[:sp]))
	if err != nil {
		return
	}
	last := line[bytes.LastIndexByte(line, ' ')+1:]
	secs, err := strconv.ParseFloat(string(last), 64)
	if err != nil {
		return
	}
	return path, s, uint32(math.Round(secs * 1000)), true
}

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)

	var total uint64
	byStatus := map[int]uint64{}
	byPath := map[string]*stat{}
	for sc.Scan() {
		path, status, ms, ok := parse(sc.Bytes())
		if !ok {
			panic("形の違う行")
		}
		total++
		byStatus[status]++
		st := byPath[string(path)] // 引くだけなのでコピーしない
		if st == nil {
			st = &stat{}
			byPath[string(path)] = st // 入れる時だけコピー
		}
		st.count++
		st.latenciesMs = append(st.latenciesMs, ms)
	}
	if err := sc.Err(); err != nil {
		panic(err)
	}

	fmt.Printf("lines %d\n", total)
	codes := make([]int, 0, len(byStatus))
	for c := range byStatus {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	for _, c := range codes {
		fmt.Printf("status %d %d\n", c, byStatus[c])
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
			pct(l, 0.50), pct(l, 0.95), pct(l, 0.99))
	}
	if os.Getenv("COUNT") != "" {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		fmt.Fprintf(os.Stderr, "allocs %d gc %d\n", m.Mallocs, m.NumGC)
	}
}

func pct(sorted []uint32, p float64) uint32 {
	rank := int(math.Ceil(p * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}

// ステップ5: 並列版。Rust の par.rs と同じく、ファイルをバイトの範囲で N 個に分け、
// goroutine ごとに自分のマップへ集計して最後に足す。
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type stat struct {
	count       uint64
	latenciesMs []uint32
}

type part struct {
	total, bad uint64
	byStatus   map[int]uint64
	byPath     map[string]*stat
	err        error
}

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
	sp2 := bytes.IndexByte(path, ' ')
	if sp2 < 0 {
		return
	}
	path = path[:sp2]
	mid := bytes.TrimLeft(rest[q2+1:], " ")
	if sp = bytes.IndexByte(mid, ' '); sp >= 0 {
		mid = mid[:sp]
	}
	s, err := strconv.Atoi(string(mid))
	if err != nil {
		return
	}
	last := bytes.TrimRight(line[bytes.LastIndexByte(line, ' ')+1:], "\r\n")
	secs, err := strconv.ParseFloat(string(last), 64)
	if err != nil {
		return
	}
	return path, s, uint32(math.Round(secs * 1000)), true
}

// work は [start, end) で始まる行を集計する。start が行の途中なら、その行は前の範囲の担当
func work(path string, start, end int64) (p part) {
	p.byStatus = map[int]uint64{}
	p.byPath = map[string]*stat{}
	f, err := os.Open(path)
	if err != nil {
		p.err = err
		return
	}
	defer f.Close()
	pos := max(start-1, 0)
	if _, err := f.Seek(pos, io.SeekStart); err != nil {
		p.err = err
		return
	}
	r := bufio.NewReaderSize(f, 1<<20)
	if start > 0 {
		skip, err := r.ReadSlice('\n')
		if err != nil {
			p.err = err
			return
		}
		pos += int64(len(skip))
	}
	for pos < end {
		line, err := r.ReadSlice('\n')
		if len(line) == 0 {
			if err != nil && err != io.EOF {
				p.err = err
			}
			return
		}
		pos += int64(len(line))
		path, status, ms, ok := parse(line)
		if !ok {
			p.bad++
			continue
		}
		p.total++
		p.byStatus[status]++
		st := p.byPath[string(path)]
		if st == nil {
			st = &stat{}
			p.byPath[string(path)] = st
		}
		st.count++
		st.latenciesMs = append(st.latenciesMs, ms)
	}
	return
}

func main() {
	path := os.Args[1]
	n := 8
	if len(os.Args) > 2 {
		n, _ = strconv.Atoi(os.Args[2])
	}
	fi, err := os.Stat(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	size := fi.Size()

	parts := make([]part, n) // 各 goroutine は自分の添字にだけ書く
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { parts[i] = work(path, size*int64(i)/int64(n), size*int64(i+1)/int64(n)) })
	}
	wg.Wait()

	all := part{byStatus: map[int]uint64{}, byPath: map[string]*stat{}}
	for _, p := range parts {
		if p.err != nil {
			fmt.Fprintln(os.Stderr, p.err)
			os.Exit(1)
		}
		all.total += p.total
		all.bad += p.bad
		for s, c := range p.byStatus {
			all.byStatus[s] += c
		}
		for k, st := range p.byPath {
			if e := all.byPath[k]; e != nil {
				e.count += st.count
				e.latenciesMs = append(e.latenciesMs, st.latenciesMs...)
			} else {
				all.byPath[k] = st
			}
		}
	}
	if all.bad > 0 {
		fmt.Fprintf(os.Stderr, "飛ばした行: %d\n", all.bad)
	}

	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	fmt.Fprintf(w, "lines %d\n", all.total)
	codes := make([]int, 0, len(all.byStatus))
	for c := range all.byStatus {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	for _, c := range codes {
		fmt.Fprintf(w, "status %d %d\n", c, all.byStatus[c])
	}
	fmt.Fprintf(w, "paths %d\n", len(all.byPath))
	keys := make([]string, 0, len(all.byPath))
	for k := range all.byPath {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if c := cmp.Compare(all.byPath[b].count, all.byPath[a].count); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	for _, k := range keys[:min(10, len(keys))] {
		l := all.byPath[k].latenciesMs
		slices.Sort(l)
		fmt.Fprintf(w, "path %s %d p50=%dms p95=%dms p99=%dms\n", k, all.byPath[k].count,
			pct(l, 0.50), pct(l, 0.95), pct(l, 0.99))
	}
}

func pct(sorted []uint32, p float64) uint32 {
	rank := int(math.Ceil(p * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}

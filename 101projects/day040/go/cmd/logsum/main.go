// ステップ4: Rust の logsum.rs と同じ、エラーを返す CLI。cmd/borrow の parse をエラーを返す形にした。
// 終了コード: 0=成功、1=ファイルを開けない・読めない、2=使い方の誤り、3=-strict で壊れた行
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type stat struct {
	count       uint64
	latenciesMs []uint32
}

// ParseError は行の形がどう違ったか
type ParseError struct {
	Reason string
	Got    string
}

func (e *ParseError) Error() string {
	if e.Got == "" {
		return e.Reason
	}
	return fmt.Sprintf("%s: %q", e.Reason, e.Got)
}

// LineError は何行目かを足して ParseError を包む
type LineError struct {
	LineNo int
	Err    error
}

func (e *LineError) Error() string { return fmt.Sprintf("%d 行目: %v", e.LineNo, e.Err) }
func (e *LineError) Unwrap() error { return e.Err }

var errUsage = errors.New("使い方: logsum [-strict] <ログのファイル>")

// parse は line の中を指す path を返す。line は次の Scan で書き換わる
func parse(line []byte) (path []byte, status int, ms uint32, err error) {
	q1 := bytes.IndexByte(line, '"')
	if q1 < 0 {
		return nil, 0, 0, &ParseError{Reason: `リクエストを囲む " がない`}
	}
	rest := line[q1+1:]
	q2 := bytes.IndexByte(rest, '"')
	if q2 < 0 {
		return nil, 0, 0, &ParseError{Reason: `リクエストを囲む " がない`}
	}
	req := rest[:q2]
	sp := bytes.IndexByte(req, ' ')
	if sp < 0 {
		return nil, 0, 0, &ParseError{Reason: "リクエストにパスがない"}
	}
	path = req[sp+1:]
	sp2 := bytes.IndexByte(path, ' ')
	if sp2 < 0 {
		return nil, 0, 0, &ParseError{Reason: "リクエストにパスがない"}
	}
	path = path[:sp2]
	mid := bytes.TrimLeft(rest[q2+1:], " ")
	if sp = bytes.IndexByte(mid, ' '); sp >= 0 {
		mid = mid[:sp]
	}
	status, err = strconv.Atoi(string(mid))
	if err != nil {
		return nil, 0, 0, &ParseError{Reason: "状態コードが数でない", Got: string(mid)}
	}
	last := bytes.TrimRight(line[bytes.LastIndexByte(line, ' ')+1:], "\r\n")
	secs, err := strconv.ParseFloat(string(last), 64)
	if err != nil {
		return nil, 0, 0, &ParseError{Reason: "応答時間が数でない", Got: string(last)}
	}
	return path, status, uint32(math.Round(secs * 1000)), nil
}

func run() error {
	strict := flag.Bool("strict", false, "壊れた行で止める")
	flag.Parse()
	if flag.NArg() != 1 {
		return errUsage
	}
	f, err := os.Open(flag.Arg(0))
	if err != nil {
		return err // *fs.PathError（"open data/nope.log: no such file or directory"）
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)

	var total, bad uint64
	lineNo := 0
	byStatus := map[int]uint64{}
	byPath := map[string]*stat{}
	for sc.Scan() {
		lineNo++
		path, status, ms, err := parse(sc.Bytes())
		if err != nil {
			if *strict {
				return &LineError{LineNo: lineNo, Err: err}
			}
			bad++
			if bad <= 3 {
				fmt.Fprintf(os.Stderr, "飛ばした: %d 行目: %v\n", lineNo, err)
			}
			continue
		}
		total++
		byStatus[status]++
		st := byPath[string(path)]
		if st == nil {
			st = &stat{}
			byPath[string(path)] = st
		}
		st.count++
		st.latenciesMs = append(st.latenciesMs, ms)
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("読み込みに失敗: %w", err)
	}
	if bad > 0 {
		fmt.Fprintf(os.Stderr, "飛ばした行: %d / %d\n", bad, lineNo)
	}
	return printReport(os.Stdout, total, byStatus, byPath)
}

func main() {
	err := run()
	if err == nil {
		return
	}
	fmt.Fprintf(os.Stderr, "logsum: %v\n", err)
	var lineErr *LineError
	switch {
	case errors.Is(err, errUsage):
		os.Exit(2)
	case errors.As(err, &lineErr):
		os.Exit(3)
	default:
		os.Exit(1)
	}
}

func printReport(out io.Writer, total uint64, byStatus map[int]uint64, byPath map[string]*stat) error {
	w := bufio.NewWriter(out)
	fmt.Fprintf(w, "lines %d\n", total)
	codes := make([]int, 0, len(byStatus))
	for c := range byStatus {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	for _, c := range codes {
		fmt.Fprintf(w, "status %d %d\n", c, byStatus[c])
	}
	fmt.Fprintf(w, "paths %d\n", len(byPath))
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
		fmt.Fprintf(w, "path %s %d p50=%dms p95=%dms p99=%dms\n", p, byPath[p].count,
			pct(l, 0.50), pct(l, 0.95), pct(l, 0.99))
	}
	// Fprintf の err は1つずつ見ず、bufio.Writer が最初の失敗を覚えているのを Flush で受け取る
	return w.Flush()
}

func pct(sorted []uint32, p float64) uint32 {
	rank := int(math.Ceil(p * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}

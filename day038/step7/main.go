// bcrypt と argon2id を、この Mac で測る: 1 回の時間・同時に N 本走らせた時の 1 秒あたりの回数と最大のメモリ・72 バイトの壁
// 使い方: go run . [同時の数]
package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

type algo struct {
	name string
	hash func(pw []byte) error
	note string
}

func argon(m, t uint32, p uint8) func([]byte) error {
	return func(pw []byte) error {
		salt := make([]byte, 16)
		rand.Read(salt)
		_ = argon2.IDKey(pw, salt, t, m, p, 32)
		return nil
	}
}

func bc(cost int) func([]byte) error {
	return func(pw []byte) error { _, err := bcrypt.GenerateFromPassword(pw, cost); return err }
}

func main() {
	conc := 8
	if len(os.Args) > 1 {
		conc, _ = strconv.Atoi(os.Args[1])
	}
	pw := []byte("the lantern keeper counts nine stars")
	algos := []algo{
		{"bcrypt cost 10 (今)", bc(10), "4 KiB"},
		{"bcrypt cost 12", bc(12), "4 KiB"},
		{"argon2id m=19MiB t=2 p=1 (OWASP)", argon(19*1024, 2, 1), "19 MiB"},
		{"argon2id m=46MiB t=1 p=1 (OWASP)", argon(46*1024, 1, 1), "46 MiB"},
		{"argon2id m=64MiB t=3 p=4 (RFC 9106)", argon(64*1024, 3, 4), "64 MiB"},
	}
	only := -1 // 1 つだけ測る（最大メモリを、アルゴリズムごとに別のプロセスで測るため。runtime の Sys は下がらない）
	if len(os.Args) > 2 {
		only, _ = strconv.Atoi(os.Args[2])
	}
	if only < 0 {
		fmt.Printf("CPU %d コア。同時 %d 本\n\n", runtime.NumCPU(), conc)
		fmt.Printf("%-38s %10s %12s\n", "", "1 回(中央値)", "回/秒")
	}
	for i, a := range algos {
		if only >= 0 && i != only {
			continue
		}
		var ds []time.Duration
		for range 15 {
			s := time.Now()
			a.hash(pw)
			ds = append(ds, time.Since(s))
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
		runtime.GC()
		var wg sync.WaitGroup
		n := conc * 6
		jobs := make(chan struct{}, n)
		for range n {
			jobs <- struct{}{}
		}
		close(jobs)
		s := time.Now()
		for range conc {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range jobs {
					a.hash(pw)
				}
			}()
		}
		wg.Wait()
		el := time.Since(s)
		fmt.Printf("%-38s %10s %12.0f\n", a.name, ds[len(ds)/2].Round(time.Millisecond), float64(n)/el.Seconds())
	}
	if only >= 0 {
		return
	}

	// 72 バイトの壁
	long := make([]byte, 100)
	for i := range long {
		long[i] = 'a'
	}
	_, err := bcrypt.GenerateFromPassword(long, 10)
	fmt.Printf("\nbcrypt に 100 バイト: %v\n", err)
	h, _ := bcrypt.GenerateFromPassword(long[:72], 10)
	fmt.Printf("bcrypt で 72 バイトで作ったものに、72 バイト + 'X' を照らす: %v（72 バイトまでしか見ない実装だと通る）\n", bcrypt.CompareHashAndPassword(h, append(long[:72:72], 'X')))
	fmt.Printf("argon2id は長さの上限なし: 100 バイト → %d バイトの出力\n", len(argon2.IDKey(long, []byte("0123456789abcdef"), 2, 19*1024, 1, 32)))
}

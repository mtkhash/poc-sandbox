// ステップ1: 非同期のストリーミングレプリケーションで、primary に書いた直後に standby で読むと見えるか。
// probe: 1件 INSERT → 確定が返ったらすぐ standby で SELECT。見えなければ見えるまで読み直し、待った時間を記録する。
// -writers N: 裏で N 接続が書き続ける（負荷の下での遅れ）。その間 pg_stat_replication を 100ms ごとに見る。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	primaryDSN = "postgres://postgres:lab@localhost:5443/lab"
	standbyDSN = "postgres://postgres:lab@localhost:5444/lab"
)

func main() {
	n := flag.Int("n", 1000, "probe の回数")
	writers := flag.Int("writers", 0, "裏で書き続ける接続の数")
	flag.Parse()
	ctx := context.Background()

	p := must(pgx.Connect(ctx, primaryDSN))
	s := must(pgx.Connect(ctx, standbyDSN))
	if _, err := p.Exec(ctx, `CREATE TABLE IF NOT EXISTS t (id bigserial PRIMARY KEY, v text NOT NULL)`); err != nil {
		log.Fatal(err)
	}

	// 参考: 往復だけの時間
	fmt.Printf("SELECT 1（standby）: %v\n", median(timeN(200, func() { s.Exec(ctx, "SELECT 1") })))

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var written atomic.Int64
	for range *writers {
		c := must(pgx.Connect(ctx, primaryDSN))
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				c.Exec(ctx, `INSERT INTO t (v) VALUES ('bg')`)
				written.Add(1)
			}
		}()
	}
	var lags []time.Duration
	var bytesBehind []int64
	if *writers > 0 {
		m := must(pgx.Connect(ctx, primaryDSN))
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				case <-time.After(100 * time.Millisecond):
				}
				var lag *time.Duration
				var b int64
				m.QueryRow(ctx, `SELECT replay_lag, pg_wal_lsn_diff(pg_current_wal_lsn(), replay_lsn)::bigint FROM pg_stat_replication`).Scan(&lag, &b)
				if lag != nil {
					lags = append(lags, *lag)
				}
				bytesBehind = append(bytesBehind, b)
			}
		}()
		time.Sleep(time.Second) // 書き込みが落ち着くまで
	}

	var insert, wait []time.Duration
	miss := 0
	start := time.Now()
	for range *n {
		t0 := time.Now()
		var id int64
		if err := p.QueryRow(ctx, `INSERT INTO t (v) VALUES ('probe') RETURNING id`).Scan(&id); err != nil {
			log.Fatal(err)
		}
		t1 := time.Now()
		insert = append(insert, t1.Sub(t0))
		for tries := 0; ; tries++ {
			var ok bool
			s.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t WHERE id = $1)`, id).Scan(&ok)
			if ok {
				if tries > 0 {
					miss++
					wait = append(wait, time.Since(t1))
				}
				break
			}
		}
	}
	elapsed := time.Since(start)
	close(stop)
	wg.Wait()

	fmt.Printf("INSERT（primary）: %v\n", median(insert))
	fmt.Printf("すぐ読んで見えなかった: %d / %d（%.1f%%）\n", miss, *n, 100*float64(miss)/float64(*n))
	if len(wait) > 0 {
		fmt.Printf("  見えるまで（確定から）: 中央値 %v・p99 %v・最大 %v\n", median(wait), pct(wait, 99), slices.Max(wait))
	}
	if *writers > 0 {
		fmt.Printf("裏の書き込み: %d 接続・%.0f 件/秒\n", *writers, float64(written.Load())/(elapsed.Seconds()+1))
		if len(lags) > 0 {
			fmt.Printf("replay_lag: 中央値 %v・最大 %v（%d 回）\n", median(lags), slices.Max(lags), len(lags))
		}
		fmt.Printf("primary との差（バイト）: 中央値 %d・最大 %d\n", median(bytesBehind), slices.Max(bytesBehind))
	}
}

func timeN(n int, f func()) []time.Duration {
	var d []time.Duration
	for range n {
		t := time.Now()
		f()
		d = append(d, time.Since(t))
	}
	return d
}

func median[T int64 | time.Duration](xs []T) T { return pct(xs, 50) }

func pct[T int64 | time.Duration](xs []T, p int) T {
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[(len(s)-1)*p/100]
}

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

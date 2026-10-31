// ステップ2: ha を同期の相手（synchronous_standby_names = 'ha'）にし、synchronous_commit ごとに
// 1接続の INSERT の時間・8接続の件/秒・書いた直後に ha と replica で読んで見えない割合を測る。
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
	haDSN      = "postgres://postgres:lab@localhost:5444/lab"
	replicaDSN = "postgres://postgres:lab@localhost:5445/lab"
)

var ctx = context.Background()

func main() {
	n := flag.Int("n", 1000, "1接続の INSERT の回数（見えない割合は ha・replica で半分ずつ）")
	dur := flag.Duration("dur", 3*time.Second, "8接続で書く時間")
	flag.Parse()

	p := connect(primaryDSN, "")
	exec(p, `CREATE TABLE IF NOT EXISTS t (id bigserial PRIMARY KEY, v text NOT NULL)`)
	exec(p, `ALTER SYSTEM SET synchronous_standby_names = 'ha'`)
	exec(p, `SELECT pg_reload_conf()`)
	time.Sleep(500 * time.Millisecond)
	var sync string
	p.QueryRow(ctx, `SELECT string_agg(application_name || '=' || sync_state, ' ' ORDER BY application_name) FROM pg_stat_replication`).Scan(&sync)
	fmt.Println("pg_stat_replication:", sync)
	ha, rep := connect(haDSN, ""), connect(replicaDSN, "")

	fmt.Println("| synchronous_commit | INSERT 1件 | 8接続の件/秒 | ha で見えない（見えるまで） | replica で見えない（見えるまで） |")
	fmt.Println("|---|---|---|---|---|")
	for _, level := range []string{"off", "local", "remote_write", "on", "remote_apply"} {
		c := connect(primaryDSN, level)
		var ins []time.Duration
		for range *n {
			t := time.Now()
			exec(c, `INSERT INTO t (v) VALUES ('x')`)
			ins = append(ins, time.Since(t))
		}
		probes := *n / 2
		if level == "off" {
			probes = 50 // 確定の時に flush しないので、WAL writer が書くまで（200ms〜）送られない
		}
		fmt.Printf("| `%s` | %v | %.0f | %s | %s |\n", level, median(ins).Round(time.Microsecond),
			throughput(level, 8, *dur), stale(c, ha, probes), stale(c, rep, probes))
		c.Close(ctx)
	}
	exec(p, `ALTER SYSTEM RESET synchronous_standby_names`)
	exec(p, `SELECT pg_reload_conf()`)
}

// 1件書いて、確定が返ったらすぐ s で読む。見えなかった回数の割合と、見えるまでの時間の中央値
func stale(c, s *pgx.Conn, n int) string {
	miss := 0
	var wait []time.Duration
	for range n {
		var id int64
		if err := c.QueryRow(ctx, `INSERT INTO t (v) VALUES ('probe') RETURNING id`).Scan(&id); err != nil {
			log.Fatal(err)
		}
		t := time.Now()
		for tries := 0; ; tries++ {
			var ok bool
			s.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t WHERE id = $1)`, id).Scan(&ok)
			if ok {
				if tries > 0 {
					miss++
				}
				wait = append(wait, time.Since(t))
				break
			}
		}
	}
	return fmt.Sprintf("%.0f%%（%v）", 100*float64(miss)/float64(n), median(wait).Round(10*time.Microsecond))
}

func throughput(level string, conns int, dur time.Duration) float64 {
	var cnt atomic.Int64
	var wg sync.WaitGroup
	deadline := time.Now().Add(dur)
	for range conns {
		c := connect(primaryDSN, level)
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer c.Close(ctx)
			for time.Now().Before(deadline) {
				exec(c, `INSERT INTO t (v) VALUES ('bg')`)
				cnt.Add(1)
			}
		}()
	}
	wg.Wait()
	return float64(cnt.Load()) / dur.Seconds()
}

func connect(dsn, level string) *pgx.Conn {
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	if level != "" {
		exec(c, "SET synchronous_commit = "+level)
	}
	return c
}

func exec(c *pgx.Conn, sql string) {
	if _, err := c.Exec(ctx, sql); err != nil {
		log.Fatal(err)
	}
}

func median(xs []time.Duration) time.Duration {
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[len(s)/2]
}

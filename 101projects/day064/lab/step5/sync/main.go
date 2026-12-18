// day64 ステップ5: 同期の standby（ha）との往復に遅れを入れた時の、INSERT 1件の時間（p50・p99）と、同時1本・8本の件/秒。
//   go run ./sync -level on -label 50ms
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

const dsn = "postgres://postgres:lab@localhost:5463/lab"

var ctx = context.Background()

func main() {
	level := flag.String("level", "on", "synchronous_commit")
	label := flag.String("label", "", "遅れの名前（出力用）")
	n := flag.Int("n", 300, "1件の時間を測る回数")
	dur := flag.Duration("dur", 10*time.Second, "件/秒を測る時間")
	flag.Parse()

	c := connect()
	defer c.Close(ctx)
	setLevel(c, *level)
	var st string
	c.QueryRow(ctx, `SELECT coalesce(string_agg(application_name || '=' || sync_state, ' '), '-') FROM pg_stat_replication`).Scan(&st)
	var ins []time.Duration
	for range *n {
		t := time.Now()
		if _, err := c.Exec(ctx, `INSERT INTO t (v) VALUES ('x')`); err != nil {
			log.Fatal(err)
		}
		ins = append(ins, time.Since(t))
	}
	slices.Sort(ins)
	p := func(q float64) time.Duration { return ins[int(float64(len(ins)-1)*q)].Round(10 * time.Microsecond) }
	fmt.Printf("%s\t%s\t%s\tp50=%v\tp99=%v\t1本=%.0f/s\t8本=%.0f/s\n", *label, *level, st, p(0.5), p(0.99),
		rate(*level, 1, *dur), rate(*level, 8, *dur))
}

func connect() *pgx.Conn {
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

func setLevel(c *pgx.Conn, level string) {
	if _, err := c.Exec(ctx, "SET synchronous_commit = "+level); err != nil {
		log.Fatal(err)
	}
}

func rate(level string, conns int, dur time.Duration) float64 {
	var done atomic.Int64
	var wg sync.WaitGroup
	stop := time.Now().Add(dur)
	for range conns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := connect()
			defer c.Close(ctx)
			setLevel(c, level)
			for time.Now().Before(stop) {
				if _, err := c.Exec(ctx, `INSERT INTO t (v) VALUES ('x')`); err != nil {
					log.Fatal(err)
				}
				done.Add(1)
			}
		}()
	}
	wg.Wait()
	return float64(done.Load()) / dur.Seconds()
}

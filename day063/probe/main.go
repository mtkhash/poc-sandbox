// probe は、database/sql のプールの振る舞いを測る（day63）
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"
	"strconv"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const dsn = "host=127.0.0.1 user=app dbname=lab sslmode=disable"

// sessions は、サーバーがこれまでに受けた接続の数（pg_stat_database.sessions）
func sessions(admin *sql.DB) int {
	time.Sleep(1200 * time.Millisecond) // 終わった接続の数が統計に載るのを待つ
	var n int
	admin.QueryRow("select pg_stat_clear_snapshot()").Scan(new(any))
	admin.QueryRow("select sessions from pg_stat_database where datname = 'lab'").Scan(&n)
	return n
}

// burst は、同時に c 本の select pg_sleep(0.01) を rounds 回くり返す
func burst(db *sql.DB, c, rounds int) []time.Duration {
	var ds []time.Duration
	for range rounds {
		t := time.Now()
		var wg sync.WaitGroup
		for range c {
			wg.Go(func() {
				if _, err := db.ExecContext(context.Background(), "select pg_sleep(0.01)"); err != nil {
					fmt.Println("ERR", err)
				}
			})
		}
		wg.Wait()
		ds = append(ds, time.Since(t).Round(100*time.Microsecond))
	}
	return ds
}

func main() {
	admin, _ := sql.Open("pgx", dsn)
	admin.SetMaxOpenConns(1)
	switch os.Args[1] {
	case "limit": // ステップ2: limit <MaxOpenConns（0 で上限なし）> <同時の本数> <期限 ms（0 でなし）>
		maxOpen, _ := strconv.Atoi(os.Args[2])
		c, _ := strconv.Atoi(os.Args[3])
		dl, _ := strconv.Atoi(os.Args[4])
		db, _ := sql.Open("pgx", dsn)
		db.SetMaxOpenConns(maxOpen)
		db.SetMaxIdleConns(max(maxOpen, c))
		var mu sync.Mutex
		var ds []time.Duration
		errs := map[string]int{}
		var peak int
		stop := make(chan struct{})
		go func() { // DB から見た、動いている接続の数の最大
			for {
				select {
				case <-stop:
					return
				default:
				}
				var n int
				admin.QueryRow("select count(*) from pg_stat_activity where datname='lab' and query like 'select pg_sleep(0.05)%' and state='active'").Scan(&n)
				peak = max(peak, n)
				time.Sleep(5 * time.Millisecond)
			}
		}()
		t0 := time.Now()
		var wg sync.WaitGroup
		for range c {
			wg.Go(func() {
				ctx := context.Background()
				if dl > 0 {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, time.Duration(dl)*time.Millisecond)
					defer cancel()
				}
				t := time.Now()
				_, err := db.ExecContext(ctx, "select pg_sleep(0.05)")
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					m := err.Error()
					if i := strings.Index(m, "FATAL"); i >= 0 {
						m = m[i:]
					}
					errs[m]++
					return
				}
				ds = append(ds, time.Since(t))
			})
		}
		wg.Wait()
		total := time.Since(t0)
		close(stop)
		s := db.Stats()
		slices.Sort(ds)
		r := func(d time.Duration) time.Duration { return d.Round(time.Millisecond) }
		if len(ds) > 0 {
			fmt.Printf("全体 %v、成功 %d（p50 %v・最大 %v）、WaitCount %d、DB で同時に動いた最大 %d\n", r(total), len(ds), r(ds[len(ds)/2]), r(ds[len(ds)-1]), s.WaitCount, peak)
		} else {
			fmt.Printf("全体 %v、成功 0、WaitCount %d、DB で同時に動いた最大 %d\n", r(total), s.WaitCount, peak)
		}
		for m, n := range errs {
			fmt.Printf("  失敗 %d: %.90s\n", n, m)
		}
	case "idle": // ステップ1: idle <MaxIdleConns（-1 で既定のまま）>
		db, _ := sql.Open("pgx", dsn)
		if n, _ := strconv.Atoi(os.Args[2]); n >= 0 {
			db.SetMaxIdleConns(n)
		}
		before := sessions(admin)
		ds := burst(db, 50, 10)
		s := db.Stats()
		db.Close()
		fmt.Printf("作った接続 %d、MaxIdleClosed %d、1回の時間 %v\n", sessions(admin)-before-0, s.MaxIdleClosed, ds)
	}
}

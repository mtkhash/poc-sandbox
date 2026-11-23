// probe は、database/sql のプールの振る舞いを測る（day63）
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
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

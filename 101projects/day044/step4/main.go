// ステップ4: n2 だけを残して n1・n3 を落とし（過半数がない）、n2 につないだ書き手と読み手が
// いつ止まり（表の窓口は n2 に置く）、1台（n3）を戻した後にいつ再開するかを見る。落ちている間に n2 へ新しくつなげるかも見る。
package main

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const dsn = "postgres://root@localhost:26252/lab?sslmode=disable"

var (
	ctx   = context.Background()
	start time.Time
	mu    sync.Mutex
)

func main() {
	c := connect()
	execSQL(c, `DROP TABLE IF EXISTS t5`)
	execSQL(c, `CREATE TABLE t5 (id INT8 PRIMARY KEY)`)
	execSQL(c, `INSERT INTO t5 VALUES (0)`)
	// 窓口を、残す n2 に置く（窓口が生きていても、過半数がないと読めるか）
	var rid int
	c.QueryRow(ctx, `SELECT range_id FROM [SHOW RANGES FROM TABLE t5]`).Scan(&rid)
	execSQL(c, fmt.Sprintf(`ALTER RANGE %d RELOCATE LEASE TO 2`, rid))
	time.Sleep(2 * time.Second)
	var lh int
	c.QueryRow(ctx, `SELECT lease_holder FROM [SHOW RANGE FROM TABLE t5 FOR ROW (0)]`).Scan(&lh)
	fmt.Printf("t5 の窓口: n%d\n", lh)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var acked []int64
	loop := func(name string, f func(*pgx.Conn, int64) error) {
		defer wg.Done()
		w := connect()
		last := time.Now()
		for seq := int64(1); ; seq++ {
			select {
			case <-stop:
				return
			default:
			}
			tctx, cancel := context.WithTimeout(ctx, 90*time.Second)
			_, err := w.Exec(tctx, "SET statement_timeout = 0")
			if err == nil {
				err = f(w, seq)
			}
			cancel()
			if err != nil {
				event(fmt.Sprintf("%s: エラー %v", name, err))
				w.Close(ctx)
				w = connect()
				continue
			}
			if gap := time.Since(last); gap > 500*time.Millisecond && !start.IsZero() {
				event(fmt.Sprintf("%s: 再開（%.1f 秒止まっていた。止まり始め +%.1fs）", name, gap.Seconds(), (time.Since(start) - gap).Seconds()))
			}
			last = time.Now()
		}
	}
	wg.Add(2)
	go loop("書き手", func(w *pgx.Conn, seq int64) error {
		_, err := w.Exec(ctx, `INSERT INTO t5 VALUES ($1)`, seq)
		if err == nil {
			mu.Lock()
			acked = append(acked, seq)
			mu.Unlock()
		}
		return err
	})
	go loop("読み手", func(w *pgx.Conn, _ int64) error {
		var n int64
		return w.QueryRow(ctx, `SELECT id FROM t5 WHERE id = 0`).Scan(&n)
	})
	time.Sleep(3 * time.Second)

	start = time.Now()
	run("docker", "kill", "day044-n1-1", "day044-n3-1")
	event("n1・n3 を落とした")
	time.Sleep(5 * time.Second)
	t := time.Now()
	nc, err := pgx.Connect(ctx, dsn)
	event(fmt.Sprintf("n2 への新しい接続: %v（%v）", err == nil, time.Since(t).Round(time.Millisecond)))
	if err == nil {
		qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_, err = nc.Exec(qctx, `SELECT 1`)
		cancel()
		event(fmt.Sprintf("その接続で SELECT 1: %v", err))
	}
	time.Sleep(25 * time.Second)
	run("docker", "start", "day044-n3-1")
	event("n3 を戻した")
	time.Sleep(30 * time.Second)
	run("docker", "start", "day044-n1-1")
	close(stop)
	wg.Wait()

	c = connect()
	var n int
	c.QueryRow(ctx, `SELECT count(*) FROM t5 WHERE id = ANY($1)`, acked).Scan(&n)
	fmt.Printf("書き手: 確定 %d 件・消えた %d 件\n", len(acked), len(acked)-n)
}

func event(s string) {
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("+%5.1fs %s\n", time.Since(start).Seconds(), s)
}

func connect() *pgx.Conn {
	for {
		c, err := pgx.Connect(ctx, dsn)
		if err == nil {
			return c
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func execSQL(c *pgx.Conn, sql string) {
	if _, err := c.Exec(ctx, sql); err != nil {
		log.Fatal(sql, ": ", err)
	}
}

func run(name string, args ...string) {
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		log.Fatal(name, args, string(out), err)
	}
}

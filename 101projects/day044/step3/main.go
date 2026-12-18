// ステップ3: 10区間に分けて窓口を n1 に4つ・n2 と n3 に3つずつ置いた表に、区間ごとに1接続（すべて n2 につなぐ）で書き続け、
// 途中で n1 を docker kill する。区間ごとに書けなかった時間・消えた件数・窓口の移り方を見る。後で n1 を戻す。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os/exec"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const dsn = "postgres://root@localhost:26252/lab?sslmode=disable"

var ctx = context.Background()

type result struct {
	acked  []int64
	unsure []int64
	maxGap time.Duration
	gapAt  time.Duration
	errs   map[string]int
}

func main() {
	victim := flag.String("kill", "n1", "落とす台")
	hold := flag.Duration("hold", 30*time.Second, "落としてから戻すまで")
	flag.Parse()

	c := connect()
	execSQL(c, `DROP TABLE IF EXISTS t4`)
	execSQL(c, `CREATE TABLE t4 (id INT8 PRIMARY KEY)`)
	execSQL(c, `ALTER TABLE t4 SPLIT AT SELECT i * 1000000 FROM generate_series(1, 9) AS i`)
	// 窓口を決めて置く: 区間 0〜3 は n1、4〜6 は n2、7〜9 は n3
	for k := range 10 {
		var id int
		c.QueryRow(ctx, fmt.Sprintf(`SELECT range_id FROM [SHOW RANGE FROM TABLE t4 FOR ROW (%d)]`, k*1000000)).Scan(&id)
		execSQL(c, fmt.Sprintf(`ALTER RANGE %d RELOCATE LEASE TO %d`, id, []int{1, 1, 1, 1, 2, 2, 2, 3, 3, 3}[k]))
	}
	time.Sleep(2 * time.Second)
	before := leaseholders(c)
	fmt.Println("落とす前の窓口:", before)

	var start time.Time
	stop := make(chan struct{})
	res := make([]*result, 10)
	var wg sync.WaitGroup
	for k := range 10 {
		res[k] = &result{errs: map[string]int{}}
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, w := res[k], connect()
			last := time.Now()
			for seq := int64(1); ; seq++ {
				select {
				case <-stop:
					return
				default:
				}
				id := int64(k)*1000000 + seq
				tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				_, err := w.Exec(tctx, `INSERT INTO t4 VALUES ($1)`, id)
				cancel()
				if err != nil {
					var pe *pgconn.PgError
					code := "接続"
					if errors.As(err, &pe) {
						code = pe.Code
					}
					r.errs[code]++
					r.unsure = append(r.unsure, id)
					w.Close(ctx)
					w = connect()
					continue
				}
				r.acked = append(r.acked, id)
				if gap := time.Since(last); gap > r.maxGap && !start.IsZero() {
					r.maxGap, r.gapAt = gap, time.Since(start)-gap
				}
				last = time.Now()
			}
		}()
	}
	time.Sleep(3 * time.Second)
	start = time.Now()
	run("docker", "kill", "day044-"+*victim+"-1")
	time.Sleep(*hold)
	during := leaseholders(c)
	run("docker", "start", "day044-"+*victim+"-1")
	restarted := time.Since(start)
	time.Sleep(30 * time.Second)
	close(stop)
	wg.Wait()
	after := leaseholders(c)

	fmt.Printf("落とした: %s（+0s）・戻した: +%.0fs\n", *victim, restarted.Seconds())
	fmt.Println("| 区間 | 窓口（前 → 落ちた間 → 戻した後） | 一番長く書けなかった | その始まり | 確定 | 消えた | エラー |")
	fmt.Println("|---|---|---|---|---|---|---|")
	for k, r := range res {
		var n int
		c.QueryRow(ctx, `SELECT count(*) FROM t4 WHERE id = ANY($1)`, r.acked).Scan(&n)
		var ghost int
		c.QueryRow(ctx, `SELECT count(*) FROM t4 WHERE id = ANY($1)`, r.unsure).Scan(&ghost)
		fmt.Printf("| %d | n%d → n%d → n%d | %.2fs | +%.1fs | %d | %d | %v（うち表にある %d） |\n", k, before[k], during[k], after[k],
			r.maxGap.Seconds(), r.gapAt.Seconds(), len(r.acked), len(r.acked)-n, r.errs, ghost)
	}
}

func leaseholders(c *pgx.Conn) []int {
	var hs []int
	for k := range 10 {
		var h int
		c.QueryRow(ctx, fmt.Sprintf(`SELECT lease_holder FROM [SHOW RANGE FROM TABLE t4 FOR ROW (%d)]`, k*1000000)).Scan(&h)
		hs = append(hs, h)
	}
	return hs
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
	if out, err := runCmd(name, args...); err != nil {
		log.Fatal(name, args, string(out), err)
	}
}

func runCmd(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

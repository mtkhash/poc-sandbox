// ステップ2: 送金を 1台の COMMIT と、2台の 2相コミット（順に・並べて）で比べる。
// A の口座は pg1、B の口座は pg2。1台の比較用に pg1 に B1 も置く。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	dsn1 = "postgres://postgres:pass@localhost:55431/bank"
	dsn2 = "postgres://postgres:pass@localhost:55432/bank"
)

// -opt "synchronous_commit=off" で、COMMIT の書き出しを待たない時と比べる
var opt = flag.String("opt", "", "接続の実行時パラメーター（例: synchronous_commit=off）")

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	n := flag.Int("n", 1000, "回数")
	flag.Parse()
	ctx := context.Background()
	q := ""
	if *opt != "" {
		q = "?" + *opt
	}
	c1, err := pgx.Connect(ctx, dsn1+q)
	must(err)
	c2, err := pgx.Connect(ctx, dsn2+q)
	must(err)

	switch flag.Arg(0) {
	case "setup":
		for _, c := range []*pgx.Conn{c1, c2} {
			_, err := c.Exec(ctx, `DROP TABLE IF EXISTS accounts; CREATE TABLE accounts(id text PRIMARY KEY, bal bigint NOT NULL CHECK (bal >= 0))`)
			must(err)
		}
		_, err = c1.Exec(ctx, `INSERT INTO accounts VALUES ('A', 1000000), ('B1', 0)`)
		must(err)
		_, err = c2.Exec(ctx, `INSERT INTO accounts VALUES ('B', 0)`)
		must(err)
	case "bench":
		for _, mode := range []string{"single", "2pc-seq", "2pc-par"} {
			bench(ctx, c1, c2, mode, *n)
		}
	case "rtt":
		// 1往復だけ（SELECT 1）の時間
		var d []time.Duration
		for i := 0; i < *n; i++ {
			t0 := time.Now()
			must(exec(ctx, c1, `SELECT 1`))
			d = append(d, time.Since(t0))
		}
		fmt.Printf("SELECT 1 n=%d 中央値 %v\n", *n, pct(d, 50))
	case "sum":
		printSum(ctx, c1, c2)
	default:
		fmt.Fprintln(os.Stderr, "usage: step2 setup|bench|sum")
	}
}

func bench(ctx context.Context, c1, c2 *pgx.Conn, mode string, n int) {
	var total, prep []time.Duration
	for i := 0; i < n; i++ {
		gid := fmt.Sprintf("%s-%d-%d", mode, os.Getpid(), i)
		t0 := time.Now()
		var tp time.Duration
		switch mode {
		case "single":
			tx, err := c1.Begin(ctx)
			must(err)
			_, err = tx.Exec(ctx, `UPDATE accounts SET bal = bal - $1 WHERE id = 'A'`, 1)
			must(err)
			_, err = tx.Exec(ctx, `UPDATE accounts SET bal = bal + $1 WHERE id = 'B1'`, 1)
			must(err)
			must(tx.Commit(ctx))
		case "2pc-seq":
			must(prepare(ctx, c1, gid, `UPDATE accounts SET bal = bal - $1 WHERE id = 'A'`))
			must(prepare(ctx, c2, gid, `UPDATE accounts SET bal = bal + $1 WHERE id = 'B'`))
			tp = time.Since(t0)
			must(exec(ctx, c1, `COMMIT PREPARED '`+gid+`'`))
			must(exec(ctx, c2, `COMMIT PREPARED '`+gid+`'`))
		case "2pc-par":
			var e1, e2 error
			par(func() { e1 = prepare(ctx, c1, gid, `UPDATE accounts SET bal = bal - $1 WHERE id = 'A'`) },
				func() { e2 = prepare(ctx, c2, gid, `UPDATE accounts SET bal = bal + $1 WHERE id = 'B'`) })
			must(e1)
			must(e2)
			tp = time.Since(t0)
			par(func() { e1 = exec(ctx, c1, `COMMIT PREPARED '`+gid+`'`) },
				func() { e2 = exec(ctx, c2, `COMMIT PREPARED '`+gid+`'`) })
			must(e1)
			must(e2)
		}
		total = append(total, time.Since(t0))
		prep = append(prep, tp)
	}
	fmt.Printf("%-8s n=%d 中央値 %v  p95 %v  うち準備まで(中央値) %v\n", mode, n, pct(total, 50), pct(total, 95), pct(prep, 50))
}

// 1台ぶんの準備: BEGIN → UPDATE → PREPARE TRANSACTION（往復3回）
func prepare(ctx context.Context, c *pgx.Conn, gid, sql string) error {
	if err := exec(ctx, c, `BEGIN`); err != nil {
		return err
	}
	if _, err := c.Exec(ctx, sql, 1); err != nil {
		return err
	}
	return exec(ctx, c, `PREPARE TRANSACTION '`+gid+`'`)
}

func exec(ctx context.Context, c *pgx.Conn, sql string) error {
	_, err := c.Exec(ctx, sql)
	return err
}

func par(fs ...func()) {
	var wg sync.WaitGroup
	for _, f := range fs {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	wg.Wait()
}

func pct(d []time.Duration, p int) time.Duration {
	s := append([]time.Duration(nil), d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[(len(s)-1)*p/100].Round(time.Microsecond)
}

func printSum(ctx context.Context, c1, c2 *pgx.Conn) {
	var a, b1, b, prepared1, prepared2 int64
	must(c1.QueryRow(ctx, `SELECT (SELECT bal FROM accounts WHERE id='A'), (SELECT bal FROM accounts WHERE id='B1'), (SELECT count(*) FROM pg_prepared_xacts)`).Scan(&a, &b1, &prepared1))
	must(c2.QueryRow(ctx, `SELECT (SELECT bal FROM accounts WHERE id='B'), (SELECT count(*) FROM pg_prepared_xacts)`).Scan(&b, &prepared2))
	fmt.Printf("A=%d B1=%d B=%d 合計=%d  準備済みの残り pg1=%d pg2=%d\n", a, b1, b, a+b1+b, prepared1, prepared2)
}

// ステップ1: 1接続で1件ずつ INSERT（autocommit）と主キーの SELECT を1,000回ずつ行い、1件の時間を比べる。
// 相手は PostgreSQL 1台・CockroachDB 1台・CockroachDB 3台（n1 につなぐ）と、3台で表の窓口（leaseholder）の台に直接つないだ時。
package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()
	targets := []struct{ name, dsn string }{
		{"PostgreSQL 1台", "postgres://postgres:lab@localhost:5446/lab"},
		{"CockroachDB 1台", "postgres://root@localhost:26260/lab?sslmode=disable"},
		{"CockroachDB 3台（n1 から）", "postgres://root@localhost:26251/lab?sslmode=disable"},
		{"CockroachDB 3台（窓口に直接）", ""},
	}
	lease := 0
	fmt.Println("| | INSERT 中央値 | INSERT p99 | SELECT 中央値 | SELECT 1 中央値 |")
	fmt.Println("|---|---|---|---|---|")
	for _, t := range targets {
		dsn, fresh := t.dsn, true
		if dsn == "" { // 前の行で作った表をそのまま使い、窓口の台（n<lease> → :2625<lease>）につなぐ
			dsn, fresh = fmt.Sprintf("postgres://root@localhost:2625%d/lab?sslmode=disable", lease), false
			t.name = fmt.Sprintf("CockroachDB 3台（窓口の n%d に直接）", lease)
		}
		c, err := pgx.Connect(ctx, dsn)
		if err != nil {
			log.Fatal(err)
		}
		if fresh {
			c.Exec(ctx, `DROP TABLE IF EXISTS t`)
			if _, err := c.Exec(ctx, `CREATE TABLE t (id INT8 PRIMARY KEY, v TEXT NOT NULL)`); err != nil {
				log.Fatal(err)
			}
		} else {
			c.Exec(ctx, `DELETE FROM t WHERE id >= 0`)
		}
		for i := range 100 { // 温める
			c.Exec(ctx, `INSERT INTO t VALUES ($1, 'w')`, -1-i)
		}
		ins := timeN(1000, func(i int) {
			if _, err := c.Exec(ctx, `INSERT INTO t VALUES ($1, 'x')`, i); err != nil {
				log.Fatal(err)
			}
		})
		sel := timeN(1000, func(i int) {
			var v string
			if err := c.QueryRow(ctx, `SELECT v FROM t WHERE id = $1`, i).Scan(&v); err != nil {
				log.Fatal(err)
			}
		})
		one := timeN(1000, func(int) { c.Exec(ctx, `SELECT 1`) })
		if strings.Contains(t.dsn, ":26251/") {
			c.QueryRow(ctx, `SELECT lease_holder FROM [SHOW RANGES FROM TABLE t WITH DETAILS] LIMIT 1`).Scan(&lease)
		}
		fmt.Printf("| %s | %v | %v | %v | %v |\n", t.name, pct(ins, 50), pct(ins, 99), pct(sel, 50), pct(one, 50))
		c.Close(ctx)
	}
}

func timeN(n int, f func(i int)) []time.Duration {
	d := make([]time.Duration, n)
	for i := range n {
		t := time.Now()
		f(i)
		d[i] = time.Since(t)
	}
	return d
}

func pct(xs []time.Duration, p int) time.Duration {
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[(len(s)-1)*p/100].Round(10 * time.Microsecond)
}

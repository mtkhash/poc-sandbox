// ステップ2: 区間（range）と窓口（leaseholder）。
//   split: 1万行の表を SPLIT AT で10区間に分け、窓口が3台にどう散らばるかを5秒ごとに見る。
//          -scatter で SCATTER して散らす。その後、n1 から各区間を読み、n1 が窓口の区間とそうでない区間で1件の SELECT の時間を比べる。
//   grow:  区間の上限を最小の 64 MiB にして約1KBの行を入れ続け、区間の数が増えるかを見る。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var ctx = context.Background()

func main() {
	mode := flag.String("mode", "split", "split・grow")
	scatter := flag.Bool("scatter", false, "分けた直後に ALTER TABLE ... SCATTER で窓口とコピーを散らす")
	watch := flag.Duration("watch", 90*time.Second, "窓口を見続ける時間")
	flag.Parse()
	c, err := pgx.Connect(ctx, "postgres://root@localhost:26251/lab?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	if *mode == "grow" {
		grow(c)
		return
	}

	exec(c, `DROP TABLE IF EXISTS t2`)
	exec(c, `CREATE TABLE t2 (id INT8 PRIMARY KEY, v TEXT NOT NULL)`)
	exec(c, `INSERT INTO t2 SELECT i, 'x' FROM generate_series(0, 9999) AS i`)
	exec(c, `ALTER TABLE t2 SPLIT AT SELECT i * 1000 FROM generate_series(1, 9) AS i`)
	if *scatter {
		exec(c, `ALTER TABLE t2 SCATTER`)
	}
	start := time.Now()
	for {
		holders := leaseholders(c)
		fmt.Printf("+%3.0fs 窓口: %v  台ごと: %s\n", time.Since(start).Seconds(), holders, perNode(holders))
		if time.Since(start) >= *watch {
			break
		}
		time.Sleep(5 * time.Second)
	}

	holders := leaseholders(c)
	var local, remote []time.Duration
	for k, h := range holders {
		for i := range 200 {
			t := time.Now()
			var v string
			if err := c.QueryRow(ctx, `SELECT v FROM t2 WHERE id = $1`, k*1000+i).Scan(&v); err != nil {
				log.Fatal(err)
			}
			if h == 1 {
				local = append(local, time.Since(t))
			} else {
				remote = append(remote, time.Since(t))
			}
		}
	}
	fmt.Printf("n1 から読む: 窓口が n1 の区間 %v（%d 件）・ほかの台の区間 %v（%d 件）\n", median(local), len(local), median(remote), len(remote))
}

// 区間 k（id が k*1000 から）の窓口の台の番号
func leaseholders(c *pgx.Conn) []int {
	var hs []int
	for k := range 10 {
		var h int
		if err := c.QueryRow(ctx, fmt.Sprintf(`SELECT lease_holder FROM [SHOW RANGE FROM TABLE t2 FOR ROW (%d)]`, k*1000)).Scan(&h); err != nil {
			log.Fatal(err)
		}
		hs = append(hs, h)
	}
	return hs
}

func perNode(hs []int) string {
	var parts []string
	for n := 1; n <= 3; n++ {
		parts = append(parts, fmt.Sprintf("n%d=%d", n, count(hs, n)))
	}
	return strings.Join(parts, " ")
}

func count(hs []int, n int) int {
	k := 0
	for _, h := range hs {
		if h == n {
			k++
		}
	}
	return k
}

func grow(c *pgx.Conn) {
	exec(c, `DROP TABLE IF EXISTS t3`)
	exec(c, `CREATE TABLE t3 (id INT8 PRIMARY KEY, v TEXT NOT NULL)`)
	exec(c, `ALTER TABLE t3 CONFIGURE ZONE USING range_min_bytes = 0, range_max_bytes = 67108864`)
	start := time.Now()
	for mb := 0; mb <= 256; mb += 16 {
		var n int
		c.QueryRow(ctx, `SELECT count(*) FROM [SHOW RANGES FROM TABLE t3]`).Scan(&n)
		fmt.Printf("+%3.0fs %3d MB 入れた: 区間 %d 個\n", time.Since(start).Seconds(), mb, n)
		// 1KB の行を 16,000 行（約16MB）
		for b := range 16 {
			base := (mb + b) * 1000
			exec(c, fmt.Sprintf(`INSERT INTO t3 SELECT i, repeat('x', 1000) FROM generate_series(%d, %d) AS i`, base, base+999))
		}
	}
	time.Sleep(10 * time.Second)
	var n int
	c.QueryRow(ctx, `SELECT count(*) FROM [SHOW RANGES FROM TABLE t3]`).Scan(&n)
	fmt.Printf("+%3.0fs 入れ終えて10秒後: 区間 %d 個\n", time.Since(start).Seconds(), n)
}

func exec(c *pgx.Conn, sql string) {
	if _, err := c.Exec(ctx, sql); err != nil {
		log.Fatal(sql, ": ", err)
	}
}

func median(xs []time.Duration) time.Duration {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[len(s)/2].Round(10 * time.Microsecond)
}

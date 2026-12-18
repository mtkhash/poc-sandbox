package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// bench は、つないだままの select 1 と、つなぐ→閉じるを n 回ずつ測る（day61 ステップ2）
func bench(dsn string, n int) {
	ctx := context.Background()
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	var one int
	for range 100 { // 温める
		c.QueryRow(ctx, "select 1", pgx.QueryExecModeSimpleProtocol).Scan(&one)
	}
	q := make([]time.Duration, n)
	for i := range n {
		t := time.Now()
		c.QueryRow(ctx, "select 1", pgx.QueryExecModeSimpleProtocol).Scan(&one)
		q[i] = time.Since(t)
	}
	c.Close(ctx)
	cn := make([]time.Duration, n)
	for i := range n {
		t := time.Now()
		c, err := pgx.Connect(ctx, dsn)
		if err != nil {
			fmt.Println("ERR", err)
			return
		}
		cn[i] = time.Since(t)
		c.Close(ctx)
	}
	fmt.Printf("query p50=%v p95=%v | connect p50=%v p95=%v\n", pct(q, 50), pct(q, 95), pct(cn, 50), pct(cn, 95))
}

func pct(d []time.Duration, p int) time.Duration {
	s := slices.Clone(d)
	slices.Sort(s)
	return s[len(s)*p/100].Round(time.Microsecond)
}

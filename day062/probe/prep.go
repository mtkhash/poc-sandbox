package main

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
)

// ステップ4: PREPARE と手元での埋め込み。mode は cache（pgx の既定）か simple
func pgPrep(dsn, mode string) {
	ctx := context.Background()
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		panic(err)
	}
	defer c.Close(ctx)
	m := pgx.QueryExecModeCacheStatement
	if mode == "simple" {
		m = pgx.QueryExecModeSimpleProtocol
	}
	var n int
	var s string
	for range 2 {
		c.QueryRow(ctx, "select $1::int + 1", m, 41).Scan(&n)
	}
	c.QueryRow(ctx, "select $1::text", m, "O'Reilly").Scan(&s)
	fmt.Println(mode, n, s)
}

func myPrep(dsn string) {
	db, _ := sql.Open("mysql", dsn)
	defer db.Close()
	var n int
	var s string
	for range 2 {
		if err := db.QueryRow("select ? + 1", 41).Scan(&n); err != nil {
			panic(err)
		}
	}
	db.QueryRow("select ?", "O'Reilly").Scan(&s)
	fmt.Println(n, s)
}

// 1000 回の p50・p95
func prepBench(kind, dsn, mode string) {
	ctx := context.Background()
	d := make([]time.Duration, 1000)
	var n int
	if kind == "pg" {
		c, err := pgx.Connect(ctx, dsn)
		if err != nil {
			panic(err)
		}
		m := pgx.QueryExecModeCacheStatement
		if mode == "simple" {
			m = pgx.QueryExecModeSimpleProtocol
		}
		for i := range 1100 {
			t := time.Now()
			c.QueryRow(ctx, "select $1::int + 1", m, i).Scan(&n)
			if i >= 100 {
				d[i-100] = time.Since(t)
			}
		}
	} else {
		db, _ := sql.Open("mysql", dsn)
		db.SetMaxIdleConns(1)
		for i := range 1100 {
			t := time.Now()
			if err := db.QueryRow("select ? + 1", i).Scan(&n); err != nil {
				panic(err)
			}
			if i >= 100 {
				d[i-100] = time.Since(t)
			}
		}
	}
	slices.Sort(d)
	fmt.Printf("p50=%v p95=%v\n", d[500].Round(time.Microsecond), d[950].Round(time.Microsecond))
}

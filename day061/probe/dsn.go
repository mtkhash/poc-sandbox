package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"
	_ "time/tzdata" // alpine には時差の表がないので、Go に埋める

	"github.com/jackc/pgx/v5"
)

// step5 は DSN の項目ごとの違いを出す（day61 ステップ5）
func step5() {
	ctx := context.Background()
	my := func(q string) *sql.DB {
		db, err := sql.Open("mysql", "app:app@tcp(mysql:3306)/lab"+q)
		if err != nil {
			panic(err)
		}
		return db
	}
	setup := my("")
	setup.Exec("drop table if exists t")
	setup.Exec("create table t (id int primary key, at datetime, s varchar(10)) charset utf8mb4")
	setup.Exec("insert into t values (1, '2026-11-20 10:00:00', 'a')")

	var at time.Time
	err := my("").QueryRow("select at from t where id=1").Scan(&at)
	fmt.Println("① parseTime なし:", err)
	err = my("?parseTime=true").QueryRow("select at from t where id=1").Scan(&at)
	fmt.Println("  parseTime あり:", at, err)

	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.FixedZone("JST", 9*3600))
	my("?parseTime=true&loc=Asia%2FTokyo").Exec("insert into t values (2, ?, 'b')", now)
	var raw string
	my("").QueryRow("select cast(at as char) from t where id=2").Scan(&raw)
	my("?parseTime=true&loc=UTC").QueryRow("select at from t where id=2").Scan(&at)
	fmt.Printf("② 書いた: %v / 表の文字: %s / loc=UTC で読む: %v / 差: %v\n", now, raw, at, at.Sub(now))

	_, err = my("?charset=utf8").Exec("insert into t values (3, now(), '🍣')")
	fmt.Println("③ charset=utf8:", err)
	_, err = my("?charset=utf8mb4").Exec("insert into t values (4, now(), '🍣')")
	fmt.Println("  charset=utf8mb4:", err)
	var cs string
	my("").QueryRow("select @@character_set_connection").Scan(&cs)
	fmt.Println("  既定の character_set_connection:", cs)

	for _, q := range []string{"", " connect_timeout=2"} {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		t := time.Now()
		_, err := pgx.Connect(c, "host=10.255.255.1 user=app password=app dbname=lab"+q)
		cancel()
		fmt.Printf("④ [%s] %v で止まる: %.80v\n", q, time.Since(t).Round(100*time.Millisecond), err)
	}

	a, _ := pgx.Connect(ctx, "host=pg user=app password=app dbname=lab sslmode=disable application_name=day61-probe statement_timeout=100")
	var names []string
	rows, _ := a.Query(ctx, "select application_name from pg_stat_activity where usename='app'")
	for rows.Next() {
		var n string
		rows.Scan(&n)
		names = append(names, fmt.Sprintf("%q", n))
	}
	fmt.Println("⑤ pg_stat_activity の application_name:", names)
	t := time.Now()
	_, err = a.Exec(ctx, "select pg_sleep(1)")
	fmt.Printf("⑥ statement_timeout=100: %v で %v\n", time.Since(t).Round(time.Millisecond), err)
}

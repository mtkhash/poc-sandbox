package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// ステップ5: 200ms の期限で長い問い合わせを止め、Go に返るまでと、DB でその問い合わせが消えるまでを測る
func cancelTest(kind string) {
	pgAdmin, _ := sql.Open("pgx", dsn)
	var db, admin *sql.DB
	q, watch := "select pg_sleep(5)", "select count(*) from pg_stat_activity where query = 'select pg_sleep(5)' and state = 'active'"
	if kind == "mysql" {
		db, _ = sql.Open("mysql", "app:app@tcp(mysql:3306)/lab")
		admin, _ = sql.Open("mysql", "app:app@tcp(mysql:3306)/lab")
		q, watch = "select sleep(5)", "select count(*) from information_schema.processlist where info = 'select sleep(5)'"
	} else {
		db, _ = sql.Open("pgx", dsn)
		admin = pgAdmin
	}
	db.Ping()
	admin.Ping()
	before := 0
	if kind == "pg" {
		before = sessions(pgAdmin)
	}
	t0 := time.Now()
	var back time.Duration
	var err error
	switch kind {
	case "pg", "mysql":
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		_, err = db.ExecContext(ctx, q)
		cancel()
		back = time.Since(t0)
	case "http-ctx", "http-noctx": // ハンドラーが r.Context() を渡すか。客は 200ms で切る
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if kind == "http-ctx" {
				db.ExecContext(r.Context(), q)
			} else {
				db.Exec(q)
			}
		})
		go http.ListenAndServe("127.0.0.1:8080", mux)
		time.Sleep(100 * time.Millisecond)
		t0 = time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:8080/", nil)
		_, err = http.DefaultClient.Do(req)
		cancel()
		back = time.Since(t0)
	}
	// DB でその問い合わせが消えるまで（最大 6 秒）
	var gone time.Duration
	for time.Since(t0) < 6*time.Second {
		var n int
		admin.QueryRow(watch).Scan(&n)
		if n == 0 {
			gone = time.Since(t0)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	extra := ""
	if kind == "pg" {
		extra = fmt.Sprintf("、増えた接続 %d", sessions(pgAdmin)-before)
	}
	fmt.Printf("Go に返る %v（%.70v）、DB で消えるまで %v%s\n", back.Round(time.Millisecond), fmt.Sprint(err), gone.Round(10*time.Millisecond), extra)
}

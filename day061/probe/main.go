// probe は、DSN で DB に繋ぎ、サーバーから見てどの通り道で来たかを出す（day61）
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
)

func main() {
	if os.Args[1] == "step5" {
		step5()
		return
	}
	kind, dsn := os.Args[1], os.Args[2]
	if kind == "fakepg" {
		fakePG(dsn) // dsn の所に、証明書と鍵の置き場所を渡す
		return
	}
	if kind == "bench" {
		n := 1000
		if v := os.Getenv("N"); v != "" { // 遠い DB では回数を減らす（ステップ6）
			fmt.Sscan(v, &n)
		}
		bench(dsn, n)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	switch kind {
	case "pg":
		c, err := pgx.Connect(ctx, dsn)
		if err != nil {
			fmt.Println("ERR", err)
			os.Exit(1)
		}
		defer c.Close(ctx)
		var addr *string
		c.QueryRow(ctx, "select inet_client_addr()::text").Scan(&addr)
		if addr == nil {
			fmt.Println("socket (inet_client_addr = NULL)")
		} else {
			fmt.Println("tcp from", *addr)
		}
		var ssl bool
		var ver *string
		c.QueryRow(ctx, "select ssl, version from pg_stat_ssl where pid = pg_backend_pid()").Scan(&ssl, &ver)
		if ssl {
			fmt.Println("  tls:", *ver)
		} else {
			fmt.Println("  tls: なし（平文）")
		}
	case "mysql":
		db, _ := sql.Open("mysql", dsn)
		defer db.Close()
		var typ, host string
		err := db.QueryRowContext(ctx, `select CONNECTION_TYPE, PROCESSLIST_HOST from performance_schema.threads where PROCESSLIST_ID = connection_id()`).Scan(&typ, &host)
		if err != nil {
			fmt.Println("ERR", err)
			os.Exit(1)
		}
		fmt.Println(typ, "host =", host)
	}
}

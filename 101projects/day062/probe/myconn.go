package main

import (
	"crypto/tls"
	"database/sql"
	"fmt"
	"os"

	"github.com/go-sql-driver/mysql"
)

// ステップ5: MySQL に1本だけ繋ぐ。keylog を渡すと、tls=kl で TLS の鍵をファイルに書く
func myConn(dsn, keylog string) {
	if keylog != "" {
		f, _ := os.Create(keylog)
		defer f.Close()
		mysql.RegisterTLSConfig("kl", &tls.Config{InsecureSkipVerify: true, KeyLogWriter: f})
	}
	db, _ := sql.Open("mysql", dsn)
	defer db.Close()
	fmt.Println("ping:", db.Ping())
}

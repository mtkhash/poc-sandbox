// probe は、捕まえる相手の接続を1本ずつ作る（day62）
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func main() {
	ctx := context.Background()
	switch os.Args[1] {
	case "pgprep":
		pgPrep(os.Args[2], os.Args[3])
	case "myconn":
		kl := ""
		if len(os.Args) > 3 {
			kl = os.Args[3]
		}
		myConn(os.Args[2], kl)
	case "myprep":
		myPrep(os.Args[2])
	case "bench":
		prepBench(os.Args[2], os.Args[3], os.Args[4])
	case "simple": // ステップ1: 接続 → select 1（simple protocol）→ 閉じる
		cfg, err := pgx.ParseConfig(os.Args[2])
		if err != nil {
			panic(err)
		}
		if len(os.Args) > 3 { // ステップ3: TLS の鍵をファイルに書き出す（SSLKEYLOGFILE と同じ形式）
			f, _ := os.Create(os.Args[3])
			defer f.Close()
			for _, fc := range append([]*pgconn.FallbackConfig{{TLSConfig: cfg.TLSConfig}}, cfg.Fallbacks...) {
				if fc.TLSConfig != nil {
					fc.TLSConfig.KeyLogWriter = f
				}
			}
		}
		c, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			fmt.Println("ERR", err)
			os.Exit(1)
		}
		var one int
		err = c.QueryRow(ctx, "select 1", pgx.QueryExecModeSimpleProtocol).Scan(&one)
		fmt.Println("select 1 =", one, err)
		c.Close(ctx)
	}
}

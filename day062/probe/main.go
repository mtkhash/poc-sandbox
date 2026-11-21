// probe は、捕まえる相手の接続を1本ずつ作る（day62）
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()
	switch os.Args[1] {
	case "simple": // ステップ1: 接続 → select 1（simple protocol）→ 閉じる
		c, err := pgx.Connect(ctx, os.Args[2])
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

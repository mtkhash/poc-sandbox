// day64 ステップ5: SELECT 1 の往復を 50 回測る（p50）。中継を通した口と直の口の差が、足した往復の遅れ
//   go run ./ping postgres://...
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()
	c, err := pgx.Connect(ctx, os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close(ctx)
	var ds []time.Duration
	for range 50 {
		t := time.Now()
		if _, err := c.Exec(ctx, "SELECT 1"); err != nil {
			log.Fatal(err)
		}
		ds = append(ds, time.Since(t))
	}
	slices.Sort(ds)
	fmt.Println(ds[25].Round(10 * time.Microsecond))
}

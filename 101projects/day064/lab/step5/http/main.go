// day64 ステップ5: api に直に GET を n 回ずつ順に送り、p50・p99（ms）を出す
//   go run ./http -token ... /timeline /users/spof64a/posts
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"time"
)

func main() {
	base := flag.String("base", "http://127.0.0.1:8101", "")
	token := flag.String("token", "", "")
	n := flag.Int("n", 50, "")
	label := flag.String("label", "", "")
	flag.Parse()
	for _, path := range flag.Args() {
		var ds []time.Duration
		for range *n {
			req, _ := http.NewRequest("GET", *base+path, nil)
			req.Header.Set("Authorization", "Bearer "+*token)
			t := time.Now()
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				log.Fatal(err)
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode != 200 {
				log.Fatalf("%s %d", path, res.StatusCode)
			}
			ds = append(ds, time.Since(t))
		}
		slices.Sort(ds)
		ms := func(d time.Duration) string { return fmt.Sprintf("%.1f", float64(d.Microseconds())/1000) }
		fmt.Printf("%s\t%s\tp50=%s\tp99=%s\n", *label, path, ms(ds[len(ds)/2]), ms(ds[len(ds)*99/100]))
	}
}

// Close を忘れた時の漏れを数える（day45 ステップ4）
//   -mode server: keep-alive の1本で path を n 回叩き、サーバー（-pid）の fd の数と状態コードを数える
//   -mode client: http.Get を n 回。-close なしでは Body を読まず閉じない。自分の fd と goroutine を数える
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"time"
)

func fds(pid string) int {
	es, _ := os.ReadDir("/proc/" + pid + "/fd")
	return len(es)
}

func main() {
	mode := flag.String("mode", "server", "server / client")
	n := flag.Int("n", 3000, "回数")
	path := flag.String("path", "/leak", "server で叩くパス")
	pid := flag.String("pid", "self", "server で fd を数えるプロセス")
	doClose := flag.Bool("close", false, "client で Body を読んで閉じる")
	every := flag.Int("every", 250, "何回ごとに出すか")
	flag.Parse()

	// 既定の http.Client にはタイムアウトがなく、サーバーが accept できないと待ち続ける
	http.DefaultClient.Timeout = 5 * time.Second
	codes := map[string]int{}
	maxFD := 0
	for i := 1; i <= *n; i++ {
		switch *mode {
		case "server":
			resp, err := http.Get("http://127.0.0.1:8080" + *path)
			if err != nil {
				codes[err.Error()]++
				break
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				codes[fmt.Sprintf("%d %s", resp.StatusCode, b)]++
			} else {
				codes["200"]++
			}
		case "client":
			resp, err := http.Get("http://127.0.0.1:8080/")
			if err != nil {
				codes[err.Error()]++
				break
			}
			codes["200"]++
			if *doClose {
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		}
		if f := fds(*pid); f > maxFD {
			maxFD = f
		}
		if i%*every == 0 {
			fmt.Printf("%5d回: fd %4d（最大 %4d）goroutine %5d\n", i, fds(*pid), maxFD, runtime.NumGoroutine())
		}
	}
	for k, v := range codes {
		fmt.Printf("  %5d件 %s\n", v, k)
	}
}

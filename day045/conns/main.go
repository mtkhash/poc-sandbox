// サーバーへの接続を大量に作る（day45 ステップ3）
//   -mode idle:  n 本つないで何も送らず d の間持つ
//   -mode burst: n 本つないでから、合図で一斉に GET を1回ずつ送る
//   -mode par:   path へ n 本同時に GET する
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

const addr = "127.0.0.1:8080"

func dialN(n int) []net.Conn {
	cs := make([]net.Conn, n)
	for i := range cs {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			panic(err)
		}
		cs[i] = c
	}
	return cs
}

func main() {
	mode := flag.String("mode", "idle", "idle / burst / par")
	n := flag.Int("n", 1000, "本数")
	d := flag.Duration("d", 10*time.Second, "idle で持つ時間")
	wait := flag.Duration("wait", 2*time.Second, "burst でつないでから送るまで")
	path := flag.String("path", "/sleep", "par で叩くパス")
	flag.Parse()

	switch *mode {
	case "idle":
		cs := dialN(*n)
		fmt.Println("つないだ", len(cs))
		time.Sleep(*d)
	case "burst":
		cs := dialN(*n)
		fmt.Println("つないだ", len(cs))
		time.Sleep(*wait)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, c := range cs {
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				<-start
				io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
				resp, err := http.ReadResponse(bufio.NewReader(c), nil)
				if err == nil {
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}(c)
		}
		t := time.Now()
		close(start)
		wg.Wait()
		fmt.Println("送って全部返るまで", time.Since(t).Round(time.Millisecond))
	case "par":
		var wg sync.WaitGroup
		t := time.Now()
		for i := 0; i < *n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, err := http.Get("http://" + addr + *path)
				if err != nil {
					panic(err)
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}()
		}
		wg.Wait()
		fmt.Println(*path, *n, "本", time.Since(t).Round(time.Millisecond))
	}
}

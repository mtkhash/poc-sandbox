// day64 ステップ5: 往復に遅れを足す TCP の中継。Docker Desktop の linuxkit では tc の netem が使えなかった（RTNETLINK Operation not supported）ので代わりに使う。
// 受けた塊に時刻を付けて列に入れ、片道の遅れ（RTT の半分）が過ぎてから相手に書く。読むのと書くのを分けるので、順番を保ったまま詰めて流れる（netem と同じく、帯域は減らさず遅れだけ足す）。
//   LISTEN=:5432 TARGET=primary:5432 RTT=50ms delay
package main

import (
	"log"
	"net"
	"os"
	"runtime"
	"time"
)

type chunk struct {
	at time.Time
	b  []byte
}

func main() {
	rtt, err := time.ParseDuration(os.Getenv("RTT"))
	if err != nil {
		log.Fatal("RTT: ", err)
	}
	ln, err := net.Listen("tcp", os.Getenv("LISTEN"))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listen %s → %s rtt %v", os.Getenv("LISTEN"), os.Getenv("TARGET"), rtt)
	for {
		c, err := ln.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			u, err := net.Dial("tcp", os.Getenv("TARGET"))
			if err != nil {
				log.Print(err)
				c.Close()
				return
			}
			go pipe(c, u, rtt/2)
			go pipe(u, c, rtt/2)
		}()
	}
}

// pipe は、from から読んだ塊を、one（片道の遅れ）の後に to へ書く
func pipe(from, to net.Conn, one time.Duration) {
	q := make(chan chunk, 4096)
	go func() {
		defer close(q)
		for {
			b := make([]byte, 64<<10)
			n, err := from.Read(b)
			if n > 0 {
				q <- chunk{time.Now(), b[:n]}
			}
			if err != nil {
				return
			}
		}
	}()
	for c := range q {
		// Docker Desktop の VM では time.Sleep が粗く、1ms を足すつもりが約 2.7ms になったので、残り 2ms からは回って待つ
		due := c.at.Add(one)
		if d := time.Until(due); d > 2*time.Millisecond {
			time.Sleep(d - 2*time.Millisecond)
		}
		for time.Now().Before(due) {
			runtime.Gosched()
		}
		if _, err := to.Write(c.b); err != nil {
			break
		}
	}
	// 片方が閉じたら両方閉じる
	from.Close()
	to.Close()
}

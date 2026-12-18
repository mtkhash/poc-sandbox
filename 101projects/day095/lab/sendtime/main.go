// day95 ステップ1: 1 通を渡す時間を、Mailpit と SES の SMTP で比べる。
// products/sns の smtp.Mailer と同じ手順（net/smtp、STARTTLS は相手が出せば、PlainAuth）を、区切りごとに時間を取りながら進める。
// 使い方: sendtime -addr mailpit:1025 -to a@example.com -n 10   （SMTP_USER・SMTP_PASS があれば AUTH する）
package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"sort"
	"time"
)

func main() {
	addr := flag.String("addr", "mailpit:1025", "")
	from := flag.String("from", "no-reply@sns.localhost", "")
	to := flag.String("to", "success@simulator.amazonses.com", "")
	n := flag.Int("n", 10, "")
	flag.Parse()
	host, _, _ := net.SplitHostPort(*addr)
	names := []string{"dial+EHLO", "STARTTLS", "AUTH", "MAIL..DATA", "QUIT", "total"}
	var all [][]time.Duration
	for i := 0; i < *n; i++ {
		var d []time.Duration
		t0 := time.Now()
		last := t0
		mark := func() { now := time.Now(); d = append(d, now.Sub(last)); last = now }
		c, err := smtp.Dial(*addr)
		must(err)
		must(c.Hello("sendtime"))
		mark()
		if ok, _ := c.Extension("STARTTLS"); ok {
			must(c.StartTLS(&tls.Config{ServerName: host}))
		}
		mark()
		if u := os.Getenv("SMTP_USER"); u != "" {
			must(c.Auth(smtp.PlainAuth("", u, os.Getenv("SMTP_PASS"), host)))
		}
		mark()
		must(c.Mail(*from))
		must(c.Rcpt(*to))
		w, err := c.Data()
		must(err)
		fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: day95 sendtime %d\r\n\r\nhello\r\n", *from, *to, i)
		must(w.Close()) // ここで相手が 250 を返すまで待つ（受け付けた＝渡し終えた）
		mark()
		must(c.Quit())
		mark()
		d = append(d, time.Since(t0))
		all = append(all, d)
		time.Sleep(1100 * time.Millisecond) // SES の sandbox は毎秒 1 通
	}
	fmt.Printf("addr=%s n=%d (ms, 中央値 / 最小 / 最大)\n", *addr, *n)
	for k, name := range names {
		var v []float64
		for _, d := range all {
			v = append(v, float64(d[k].Microseconds())/1000)
		}
		sort.Float64s(v)
		fmt.Printf("%-10s %8.2f %8.2f %8.2f\n", name, v[len(v)/2], v[0], v[len(v)-1])
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// ステップ4: Patroni に昇格を任せる。HAProxy（:5450）と複数ホストの DSN（target_session_attrs=read-write）の
// 2通りで書き続け、primary の台に障害を起こして、書けなかった時間・各台の役割が変わった時刻・消えた件数を見る。
//   -scenario kill:      primary のコンテナごと止める（後で docker start）
//   -scenario pgkill:    primary の postgres だけを SIGKILL（Patroni は生きている）
//   -scenario partition: primary の台をネットワークから外す（etcd にも届かない。後でつなぎ直す）
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ctx     = context.Background()
	nodes   = []string{"pg1", "pg2", "pg3"}
	writers = []struct{ name, dsn string }{
		{"HAProxy", "postgres://postgres:lab@localhost:5450/lab?connect_timeout=1"},
		{"複数ホスト", "postgres://postgres:lab@localhost:5461,localhost:5462,localhost:5463/lab?connect_timeout=1&target_session_attrs=read-write"},
	}
	start time.Time
	mu    sync.Mutex
)

func main() {
	scenario := flag.String("scenario", "kill", "kill・pgkill・partition")
	hold := flag.Duration("hold", 50*time.Second, "障害を起こしてから戻すまで")
	flag.Parse()

	c, err := pgx.Connect(ctx, writers[0].dsn)
	if err != nil {
		log.Fatal(err)
	}
	c.Exec(ctx, `CREATE TABLE IF NOT EXISTS t (id bigint PRIMARY KEY)`)
	c.Exec(ctx, `TRUNCATE t`) // 書き手の id は毎回 1 から振る
	c.Close(ctx)
	leader := ""
	for _, n := range nodes {
		if role(n) == "primary" {
			leader = n
		}
	}
	fmt.Printf("scenario=%s leader=%s\n", *scenario, leader)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	acked := make([][]int64, len(writers))
	for i, w := range writers {
		wg.Add(1)
		go func() { defer wg.Done(); acked[i] = write(i, w.name, w.dsn, stop) }()
	}
	go watch(stop)
	time.Sleep(3 * time.Second)

	start = time.Now()
	ctr := "step4-" + leader + "-1"
	switch *scenario {
	case "kill":
		run("docker", "kill", ctr)
	case "pgkill":
		run("docker", "exec", ctr, "bash", "-c", "kill -9 $(head -1 /var/lib/postgresql/data/pg/postmaster.pid)")
	case "partition":
		run("docker", "network", "disconnect", "step4_default", ctr)
	}
	event("障害: " + *scenario + " " + leader)
	time.Sleep(*hold)
	switch *scenario {
	case "kill":
		run("docker", "start", ctr)
	case "partition":
		run("docker", "network", "connect", "--alias", leader, "step4_default", ctr)
	}
	event("戻した: " + leader)
	time.Sleep(30 * time.Second)
	close(stop)
	wg.Wait()

	c, err = pgx.Connect(ctx, writers[0].dsn)
	if err != nil {
		log.Fatal(err)
	}
	for i, w := range writers {
		var n int
		c.QueryRow(ctx, `SELECT count(*) FROM t WHERE id = ANY($1)`, acked[i]).Scan(&n)
		fmt.Printf("%s: 確定 %d 件・消えた %d 件\n", w.name, len(acked[i]), len(acked[i])-n)
	}
	fmt.Println(run("docker", "exec", "step4-pg3-1", "patronictl", "-c", "/tmp/patroni.yml", "list"))
}

// 1接続で書き続け、0.2 秒より長く書けなかった間を記録する。エラーならつなぎ直す
func write(i int, name, dsn string, stop chan struct{}) []int64 {
	var ids []int64
	var c *pgx.Conn
	last := time.Now()
	for seq := int64(1); ; seq++ {
		select {
		case <-stop:
			return ids
		default:
		}
		if c == nil {
			var err error
			if c, err = pgx.Connect(ctx, dsn); err != nil {
				c = nil
				time.Sleep(50 * time.Millisecond)
				continue
			}
		}
		id := int64(i)*1e9 + seq
		tctx, cancel := context.WithTimeout(ctx, time.Second)
		_, err := c.Exec(tctx, `INSERT INTO t VALUES ($1)`, id)
		cancel()
		if err != nil {
			c.Close(ctx)
			c = nil
			continue
		}
		ids = append(ids, id)
		if gap := time.Since(last); gap > 200*time.Millisecond && !start.IsZero() {
			event(fmt.Sprintf("%s: %.1f 秒書けなかった", name, gap.Seconds()))
		}
		last = time.Now()
	}
}

// 各台の役割（primary・replica・停止）を見張り、変わった時に記録する
func watch(stop chan struct{}) {
	prev := map[string]string{}
	for {
		select {
		case <-stop:
			return
		default:
		}
		for _, n := range nodes {
			r := role(n)
			if prev[n] != "" && r != prev[n] && !start.IsZero() {
				event(fmt.Sprintf("%s: %s → %s", n, prev[n], r))
			}
			prev[n] = r
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// 台の中からソケットでつなぐ（ネットワークを外した台も見える）
func role(n string) string {
	out := run("docker", "exec", "step4-"+n+"-1", "psql", "-U", "postgres", "-Atc", "SELECT pg_is_in_recovery()")
	switch strings.TrimSpace(out) {
	case "f":
		return "primary"
	case "t":
		return "replica"
	}
	return "停止"
}

func event(s string) {
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("+%5.1fs %s\n", time.Since(start).Seconds(), s)
}

func run(name string, args ...string) string {
	b, _ := exec.Command(name, args...).CombinedOutput()
	return string(b)
}

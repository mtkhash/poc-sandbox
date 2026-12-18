// ステップ3: 8接続で書いている最中に primary を docker kill し、ha を pg_promote() で昇格させる。
// 確定を受け取ったのに新しい primary にない（消えた）・エラーが返ったのにある（幽霊）を数え、
// replica が新しい primary に付いていけるかを見る（-upstream primary なら接続先を ha に直す、ha ならカスケードでそのまま）。
// -partition 1s: kill の前に ha だけをネットワークから外し、その間も書き続ける（ha が遅れた・切れた所で primary が落ちる）。
// 毎回 docker compose down -v && REPLICA_UPSTREAM=<upstream> docker compose up -d --wait から始める。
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

const (
	primaryDSN = "postgres://postgres:lab@localhost:5443/lab"
	haDSN      = "postgres://postgres:lab@localhost:5444/lab"
	replicaDSN = "postgres://postgres:lab@localhost:5445/lab"
	writers    = 8
)

var ctx = context.Background()

func main() {
	level := flag.String("mode", "on", "synchronous_commit（local なら同期の相手なし）")
	partition := flag.Duration("partition", 0, "kill の前に ha をネットワークから外しておく時間")
	upstream := flag.String("upstream", "primary", "replica のつなぎ先（compose の REPLICA_UPSTREAM と合わせる）")
	flag.Parse()

	p := connect(primaryDSN)
	execSQL(p, `CREATE TABLE t (id bigint PRIMARY KEY)`)
	names := "ha"
	if *level == "local" {
		names = ""
	}
	execSQL(p, fmt.Sprintf(`ALTER SYSTEM SET synchronous_standby_names = '%s'`, names))
	execSQL(p, `SELECT pg_reload_conf()`)
	time.Sleep(500 * time.Millisecond)

	// 書き手 w は id = w*1e9 + 連番。確定が返った id と、エラーで終わった最後の1件を覚える
	acked := make([][]int64, writers)
	unsure := make([]int64, writers)
	var wg sync.WaitGroup
	for w := range writers {
		c := connect(primaryDSN)
		execSQL(c, "SET synchronous_commit = "+*level)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := int64(1); ; i++ {
				id := int64(w)*1e9 + i
				if _, err := c.Exec(ctx, `INSERT INTO t VALUES ($1)`, id); err != nil {
					unsure[w] = id
					return
				}
				acked[w] = append(acked[w], id)
			}
		}()
	}
	time.Sleep(2 * time.Second)
	count := func() int {
		n := 0
		for _, a := range acked {
			n += len(a)
		}
		return n
	}
	before := 0
	if *partition > 0 {
		before = count()
		run("docker", "network", "disconnect", "day043_default", "day043-ha-1")
		time.Sleep(*partition)
	}
	run("docker", "kill", "day043-primary-1")
	killed := time.Now()
	wg.Wait()
	fmt.Printf("mode=%s upstream=%s partition=%v: 確定を受け取った %d 件\n", *level, *upstream, *partition, count())
	if *partition > 0 {
		fmt.Printf("  うち ha を外している間に %d 件\n", count()-before)
		run("docker", "network", "connect", "--alias", "ha", "day043_default", "day043-ha-1")
		time.Sleep(time.Second) // 公開ポートがつながり直すまで
	}

	ha, rep := connect(haDSN), connect(replicaDSN)
	haLSN, repLSN := lsn(ha), lsn(rep)
	var ahead int64
	ha.QueryRow(ctx, `SELECT pg_wal_lsn_diff($1, $2)::bigint`, repLSN, haLSN).Scan(&ahead)
	fmt.Printf("落ちた後に受け取っていた WAL: ha %s・replica %s（replica が %d バイト先）\n", haLSN, repLSN, ahead)

	t0 := time.Now()
	execSQL(ha, `SELECT pg_promote(true, 60)`)
	promoted := time.Since(t0)
	for {
		if _, err := ha.Exec(ctx, `INSERT INTO t VALUES (-1)`); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	fmt.Printf("pg_promote() %v・書けるまで %v（kill から %v）\n", promoted.Round(time.Millisecond), time.Since(t0).Round(time.Millisecond), time.Since(killed).Round(time.Millisecond))

	lost, ghost := 0, 0
	for w := range writers {
		var n int
		ha.QueryRow(ctx, `SELECT count(*) FROM t WHERE id = ANY($1)`, acked[w]).Scan(&n)
		lost += len(acked[w]) - n
		var ok bool
		ha.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t WHERE id = $1)`, unsure[w]).Scan(&ok)
		if ok {
			ghost++
		}
	}
	fmt.Printf("消えた %d 件・幽霊 %d / %d 件\n", lost, ghost, writers)

	// replica を新しい primary（ha）につなぎ直す。カスケードなら何もしない
	if *upstream == "primary" {
		execSQL(ha, `SELECT pg_create_physical_replication_slot('replica')`)
		execSQL(rep, `ALTER SYSTEM SET primary_conninfo = 'host=ha user=repl password=repl application_name=replica'`)
		execSQL(rep, `SELECT pg_reload_conf()`)
	}
	execSQL(ha, `INSERT INTO t VALUES (-2)`)
	t1 := time.Now()
	for {
		var ok bool
		rep.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t WHERE id = -2)`).Scan(&ok)
		if ok {
			fmt.Printf("replica: %v で付いていけた\n", time.Since(t1).Round(100*time.Millisecond))
			break
		}
		// 新しい primary の歴史（タイムライン2）が、replica が当てた所より前で分かれていると付いていけない
		if logs := run("docker", "logs", "day043-replica-1"); strings.Contains(logs, "forked off") {
			fmt.Println("replica: 付いていけない（new timeline 2 forked off ... before current recovery point）")
			break
		}
		if time.Since(t1) > 90*time.Second {
			fmt.Println("replica: 90秒たっても付いていけない")
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func lsn(c *pgx.Conn) string {
	var s string
	c.QueryRow(ctx, `SELECT pg_last_wal_receive_lsn()::text`).Scan(&s)
	return s
}

func run(name string, args ...string) string {
	out, _ := execCmd(name, args...)
	return out
}

func execCmd(name string, args ...string) (string, error) {
	b, err := exec.Command(name, args...).CombinedOutput()
	return string(b), err
}

func connect(dsn string) *pgx.Conn {
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	return c
}

func execSQL(c *pgx.Conn, sql string) {
	if _, err := c.Exec(ctx, sql); err != nil {
		log.Fatal(sql, ": ", err)
	}
}

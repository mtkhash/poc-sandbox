// ステップ3: 調整役が落ちた時を、2相コミットと outbox ＋補償（Saga）で比べる。
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	dsn1    = "postgres://postgres:pass@localhost:55431/bank"
	dsn2    = "postgres://postgres:pass@localhost:55432/bank"
	total   = 1000
	decFile = "step3/decisions.log" // 調整役の決定の記録
)

var ctx = context.Background()

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func conn(dsn string) *pgx.Conn {
	c, err := pgx.Connect(ctx, dsn)
	must(err)
	return c
}

func exec(c *pgx.Conn, sql string, args ...any) error {
	_, err := c.Exec(ctx, sql, args...)
	return err
}

func main() {
	crash := flag.String("crash", "", "落ちる点")
	frozen := flag.Bool("frozen", false, "B の口座を凍結して入金を断らせる")
	flag.Parse()
	c1, c2 := conn(dsn1), conn(dsn2)
	switch flag.Arg(0) {
	case "reset":
		reset(c1, c2, *frozen)
	case "2pc":
		twoPC(c1, c2, *crash)
	case "probe":
		probe(c1, c2)
	case "recover":
		recoverTx(c1, c2, flag.Arg(1) == "log")
	case "outbox":
		outbox(c1, *crash)
	case "relay":
		relayOnce(c1, c2, *crash)
	case "saga":
		saga(c1, c2)
	default:
		fmt.Fprintln(os.Stderr, "usage: step3 reset|2pc|probe|recover [log]|outbox|relay|saga")
	}
}

func reset(c1, c2 *pgx.Conn, frozen bool) {
	for _, c := range []*pgx.Conn{c1, c2} {
		rows, err := c.Query(ctx, `SELECT gid FROM pg_prepared_xacts`)
		must(err)
		gids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		must(err)
		for _, g := range gids {
			must(exec(c, `ROLLBACK PREPARED '`+g+`'`))
		}
		must(exec(c, `DROP TABLE IF EXISTS accounts, outbox, inbox;
			CREATE TABLE accounts(id text PRIMARY KEY, bal bigint NOT NULL CHECK (bal >= 0), frozen bool NOT NULL DEFAULT false)`))
	}
	must(exec(c1, `INSERT INTO accounts VALUES ('A', $1)`, total))
	must(exec(c1, `CREATE TABLE outbox(id serial PRIMARY KEY, amount bigint, sent_at timestamptz, compensated_at timestamptz)`))
	must(exec(c2, `INSERT INTO accounts VALUES ('B', 0, $1)`, frozen))
	must(exec(c2, `CREATE TABLE inbox(msg_id text PRIMARY KEY, result text)`))
	os.Remove(decFile)
}

// 2相コミットで A → B に 1 送る。X: 両方の PREPARE の後、Y: pg1 の COMMIT PREPARED の後で落ちる
func twoPC(c1, c2 *pgx.Conn, crash string) {
	gid := fmt.Sprintf("xfer-%d", time.Now().UnixNano())
	for _, p := range []struct {
		c   *pgx.Conn
		sql string
	}{{c1, `UPDATE accounts SET bal = bal - 1 WHERE id = 'A'`}, {c2, `UPDATE accounts SET bal = bal + 1 WHERE id = 'B'`}} {
		must(exec(p.c, `BEGIN`))
		must(exec(p.c, p.sql))
		must(exec(p.c, `PREPARE TRANSACTION '`+gid+`'`))
	}
	// 決定を先にディスクへ残す（recover log で使う）
	f, err := os.OpenFile(decFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	must(err)
	if crash != "X" {
		fmt.Fprintf(f, "%s commit\n", gid)
		must(f.Sync())
	}
	f.Close()
	if crash == "X" {
		fmt.Println("落ちる点 X: 両方 PREPARE 済み", gid)
		os.Exit(1)
	}
	must(exec(c1, `COMMIT PREPARED '`+gid+`'`))
	if crash == "Y" {
		fmt.Println("落ちる点 Y: pg1 だけ COMMIT PREPARED 済み", gid)
		os.Exit(1)
	}
	must(exec(c2, `COMMIT PREPARED '`+gid+`'`))
	fmt.Println("確定", gid)
}

func probe(c1, c2 *pgx.Conn) {
	for i, c := range []*pgx.Conn{c1, c2} {
		rows, err := c.Query(ctx, `SELECT gid, prepared::time(0)::text FROM pg_prepared_xacts`)
		must(err)
		for rows.Next() {
			var g, t string
			must(rows.Scan(&g, &t))
			fmt.Printf("pg%d 準備済み: %s（%s）\n", i+1, g, t)
		}
	}
	printSum(c1, c2)
	// 読む: 待つか
	t0 := time.Now()
	var a int64
	must(c1.QueryRow(ctx, `SELECT bal FROM accounts WHERE id='A'`).Scan(&a))
	fmt.Printf("SELECT A = %d（%v）\n", a, time.Since(t0).Round(time.Microsecond))
	// 書く: lock_timeout 3秒で待つか
	must(exec(c1, `SET lock_timeout = '3s'`))
	t0 = time.Now()
	err := exec(c1, `UPDATE accounts SET bal = bal WHERE id='A'`)
	fmt.Printf("UPDATE A: %v（%v）\n", errText(err), time.Since(t0).Round(time.Millisecond))
}

func errText(err error) string {
	if err == nil {
		return "通った"
	}
	return err.Error()
}

func printSum(c1, c2 *pgx.Conn) int64 {
	var a, b int64
	must(c1.QueryRow(ctx, `SELECT bal FROM accounts WHERE id='A'`).Scan(&a))
	must(c2.QueryRow(ctx, `SELECT bal FROM accounts WHERE id='B'`).Scan(&b))
	fmt.Printf("A=%d B=%d 合計=%d\n", a, b, a+b)
	return a + b
}

// 宙ぶらりんの片付け。useLog なしは参加者の一覧だけを見る（何も決められない）
func recoverTx(c1, c2 *pgx.Conn, useLog bool) {
	dec := map[string]string{}
	if useLog {
		if f, err := os.Open(decFile); err == nil {
			s := bufio.NewScanner(f)
			for s.Scan() {
				if k, v, ok := strings.Cut(s.Text(), " "); ok {
					dec[k] = v
				}
			}
			f.Close()
		}
	}
	for i, c := range []*pgx.Conn{c1, c2} {
		rows, err := c.Query(ctx, `SELECT gid FROM pg_prepared_xacts`)
		must(err)
		gids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		must(err)
		for _, g := range gids {
			switch {
			case !useLog:
				fmt.Printf("pg%d %s: 参加者の一覧だけでは、ほかの台が確定したか分からない\n", i+1, g)
			case dec[g] == "commit":
				must(exec(c, `COMMIT PREPARED '`+g+`'`))
				fmt.Printf("pg%d %s: 記録が commit → COMMIT PREPARED\n", i+1, g)
			default:
				// 決定の記録がない = 調整役は commit を決めていない → 取り消してよい
				must(exec(c, `ROLLBACK PREPARED '`+g+`'`))
				fmt.Printf("pg%d %s: 記録なし → ROLLBACK PREPARED\n", i+1, g)
			}
		}
	}
	printSum(c1, c2)
}

// outbox: A から引くのと「送る予定」を pg1 の1つのトランザクションで書く
func outbox(c1 *pgx.Conn, crash string) {
	tx, err := c1.Begin(ctx)
	must(err)
	must(execTx(tx, `UPDATE accounts SET bal = bal - 1 WHERE id = 'A'`))
	must(execTx(tx, `INSERT INTO outbox(amount) VALUES (1)`))
	must(tx.Commit(ctx))
	if crash != "" {
		fmt.Println("outbox: pg1 の COMMIT の後で落ちる（入金はまだ）")
		os.Exit(1)
	}
}

func execTx(tx pgx.Tx, sql string, args ...any) error {
	_, err := tx.Exec(ctx, sql, args...)
	return err
}

var errFrozen = errors.New("B の口座は凍結中")

// relay を1回: 未送信を取り、pg2 に入金（inbox で重複を除く）、送った印を付ける。入金を断られたら A に返金（補償）
func relayOnce(c1, c2 *pgx.Conn, crash string) int {
	tx1, err := c1.Begin(ctx)
	must(err)
	defer tx1.Rollback(ctx)
	rows, err := tx1.Query(ctx, `SELECT id, amount FROM outbox WHERE sent_at IS NULL AND compensated_at IS NULL ORDER BY id FOR UPDATE SKIP LOCKED`)
	must(err)
	type msg struct{ ID, Amount int64 }
	msgs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[msg])
	must(err)
	for _, m := range msgs {
		res := credit(c2, fmt.Sprintf("outbox-%d", m.ID), m.Amount)
		if crash == "after-credit" {
			fmt.Println("relay: 入金の後、送った印の前で落ちる")
			os.Exit(1)
		}
		if res == "rejected" {
			must(execTx(tx1, `UPDATE accounts SET bal = bal + $1 WHERE id = 'A'`, m.Amount))
			must(execTx(tx1, `UPDATE outbox SET compensated_at = now() WHERE id = $1`, m.ID))
			fmt.Printf("relay: outbox-%d 入金を断られた → A に返金（補償）\n", m.ID)
		} else {
			must(execTx(tx1, `UPDATE outbox SET sent_at = now() WHERE id = $1`, m.ID))
			fmt.Printf("relay: outbox-%d %s\n", m.ID, res)
		}
	}
	must(tx1.Commit(ctx))
	return len(msgs)
}

// 受け手（pg2）: inbox に msg_id を入れられた時だけ入金する。結果も inbox に残し、2回目は同じ結果を返す
func credit(c2 *pgx.Conn, msgID string, amount int64) string {
	tx, err := c2.Begin(ctx)
	must(err)
	defer tx.Rollback(ctx)
	var prev string
	err = tx.QueryRow(ctx, `SELECT result FROM inbox WHERE msg_id = $1`, msgID).Scan(&prev)
	if err == nil {
		return "重複（" + prev + " 済み）→ 何もしない"
	}
	var frozen bool
	must(tx.QueryRow(ctx, `SELECT frozen FROM accounts WHERE id = 'B' FOR UPDATE`).Scan(&frozen))
	result := "credited"
	if frozen {
		result = "rejected"
	} else {
		must(execTx(tx, `UPDATE accounts SET bal = bal + $1 WHERE id = 'B'`, amount))
	}
	must(execTx(tx, `INSERT INTO inbox VALUES ($1, $2)`, msgID, result))
	must(tx.Commit(ctx))
	return result
}

// Saga: 送金 → relay を 100ms ごと、読み手は 2ms ごとに合計を見て、合わない時間を測る
func saga(c1, c2 *pgx.Conn) {
	r1, r2 := conn(dsn1), conn(dsn2)
	done := make(chan struct{})
	var bad, seen int
	var firstBad, lastBad time.Time
	go func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			var a, b int64
			must(r1.QueryRow(ctx, `SELECT bal FROM accounts WHERE id='A'`).Scan(&a))
			must(r2.QueryRow(ctx, `SELECT bal FROM accounts WHERE id='B'`).Scan(&b))
			seen++
			if a+b != total {
				if bad == 0 {
					firstBad = time.Now()
				}
				bad++
				lastBad = time.Now()
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	outbox(c1, "")
	tick := time.NewTicker(100 * time.Millisecond)
	for range tick.C {
		if relayOnce(c1, c2, "") > 0 {
			break
		}
	}
	time.Sleep(50 * time.Millisecond)
	close(done)
	time.Sleep(10 * time.Millisecond)
	fmt.Printf("読み手: %d 回のうち合計が合わない %d 回、約 %v の間\n", seen, bad, lastBad.Sub(firstBad).Round(time.Millisecond))
	printSum(c1, c2)
}

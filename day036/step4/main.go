// ステップ4の実験: 表を分けた場合（account.users と social.profiles）の「登録 → プロフィール作成」を、3つの渡し方で比べる。
// それぞれで、社会の側の処理が失敗した時・途中で落ちた時に、2つの表がどういう状態で残るかを見る。
// account は exp_account、social は exp_social のロールで繋ぐ（ステップ3と同じく、相手の表は触れない）
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ctx = context.Background()

const base = "127.0.0.1:5436/sns_step4"

func open(user string) *pgxpool.Pool {
	p, err := pgxpool.New(ctx, "postgres://"+user+":exp@"+base)
	if err != nil {
		panic(err)
	}
	return p
}

// Faults は、わざと起こす失敗
type Faults struct {
	SocialFails      bool // social の処理が失敗する（社会の側が落ちている・エラーを返す）
	CrashAfterSocial bool // social が成功した直後に、account の側が落ちる（コミットや応答の前）
}

var errSocial = errors.New("social: 失敗（注入）")
var errCrash = errors.New("account: social の後で落ちた（注入）")

type Env struct{ acct, soc, admin *pgxpool.Pool }

// socialCreateProfile は、social のモジュールが持つ口（自分のロールで、自分の表に書く）
func (e Env) socialCreateProfile(f Faults, id, name, display string) error {
	if f.SocialFails {
		return errSocial
	}
	_, err := e.soc.Exec(ctx, `INSERT INTO social.profiles (user_id, name, display_name) VALUES ($1, $2, $3) ON CONFLICT (user_id) DO NOTHING`, id, name, display)
	return err
}

func (e Env) insertUser(q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, name string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `INSERT INTO account.users (name, password_hash) VALUES ($1, 'x') RETURNING id::text`, name).Scan(&id)
	return id, err
}

// ---- A: 同期の口。account が自分で commit した後に、social の口を呼ぶ ----

func (e Env) registerSync(f Faults, name string) error {
	id, err := e.insertUser(e.acct, name) // 自分の commit（1文だけなので自動）
	if err != nil {
		return err
	}
	if err := e.socialCreateProfile(f, id, name, name); err != nil {
		return err
	}
	if f.CrashAfterSocial {
		return errCrash // profile は作られたが、応答は返らなかった
	}
	return nil
}

// ---- A2: A に、失敗したら account の行を消す（補償）を足す。消すのも失敗しうる ----

func (e Env) registerSyncCompensate(f Faults, name string, compensationFails bool) error {
	id, err := e.insertUser(e.acct, name)
	if err != nil {
		return err
	}
	if err := e.socialCreateProfile(f, id, name, name); err != nil {
		if compensationFails {
			return fmt.Errorf("%w（補償の DELETE も失敗）", err)
		}
		_, derr := e.acct.Exec(ctx, `DELETE FROM account.users WHERE id = $1`, id)
		if derr != nil {
			return derr
		}
		return err
	}
	return nil
}

// ---- B1: 同じトランザクションで、account の接続から social の表に直接書く ----

func (e Env) registerTxDirect(f Faults, name string) error {
	tx, err := e.acct.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := e.insertUser(tx, name)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO social.profiles (user_id, name, display_name) VALUES ($1, $2, $2)`, id, name); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- B2: 同じトランザクションで、social が公開した DB の関数（口）を呼ぶ ----

func (e Env) registerTxFunc(f Faults, name string) error {
	tx, err := e.acct.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := e.insertUser(tx, name)
	if err != nil {
		return err
	}
	if f.SocialFails {
		return errSocial // 関数を呼ぶ前後で失敗 → Rollback で account の行も消える
	}
	if _, err := tx.Exec(ctx, `SELECT social.create_profile($1, $2, $2)`, id, name); err != nil {
		return err
	}
	if f.CrashAfterSocial {
		return errCrash // commit の前に落ちる → 両方巻き戻る
	}
	return tx.Commit(ctx)
}

// ---- C: outbox。account は自分の表に「知らせ」を同じトランザクションで書き、別の処理（relay）が social を呼ぶ ----

func (e Env) registerOutbox(name string) error {
	tx, err := e.acct.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := e.insertUser(tx, name)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO account.outbox (user_id, name, display_name) VALUES ($1, $2, $2)`, id, name); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// relay は、まだ済んでいない知らせを social に渡し、済んだら印を付ける（少なくとも1回届ける）。渡した結果と、印を付ける前に落ちるかを注入できる
func (e Env) relay(f Faults) (delivered int, err error) {
	rows, err := e.acct.Query(ctx, `SELECT id, user_id::text, name, display_name FROM account.outbox WHERE done_at IS NULL ORDER BY id`)
	if err != nil {
		return 0, err
	}
	type msg struct {
		id            int64
		uid, name, dn string
	}
	var ms []msg
	for rows.Next() {
		var m msg
		if err := rows.Scan(&m.id, &m.uid, &m.name, &m.dn); err != nil {
			return 0, err
		}
		ms = append(ms, m)
	}
	rows.Close()
	for _, m := range ms {
		if err := e.socialCreateProfile(f, m.uid, m.name, m.dn); err != nil {
			continue // 印を付けない → 次の回でもう一度
		}
		if f.CrashAfterSocial {
			return delivered, errCrash // 渡したが、印を付ける前に落ちた
		}
		if _, err := e.acct.Exec(ctx, `UPDATE account.outbox SET done_at = now() WHERE id = $1`, m.id); err != nil {
			return delivered, err
		}
		delivered++
	}
	return delivered, nil
}

// ---- 状態の見え方 ----

func (e Env) state(name string) string {
	var users, profiles, pending int
	_ = e.admin.QueryRow(ctx, `SELECT count(*) FROM account.users WHERE name = $1`, name).Scan(&users)
	_ = e.admin.QueryRow(ctx, `SELECT count(*) FROM social.profiles WHERE name = $1`, name).Scan(&profiles)
	_ = e.admin.QueryRow(ctx, `SELECT count(*) FROM account.outbox WHERE name = $1 AND done_at IS NULL`, name).Scan(&pending)
	s := fmt.Sprintf("users=%d profiles=%d", users, profiles)
	if pending > 0 {
		s += fmt.Sprintf(" 未配達=%d", pending)
	}
	switch {
	case users == 1 && profiles == 0:
		s += " ← 登録はあるのにプロフィールがない"
	case users == 0 && profiles == 1:
		s += " ← プロフィールだけある"
	}
	return s
}

func short(err error) string {
	if err == nil {
		return "成功（201）"
	}
	m := err.Error()
	switch {
	case strings.Contains(m, "permission denied"):
		return "permission denied"
	case strings.Contains(m, "duplicate key"):
		return "名前が使われている（409）"
	}
	return "エラー: " + m
}

func main() {
	e := Env{acct: open("exp_account"), soc: open("exp_social")}
	var err error
	e.admin, err = pgxpool.New(ctx, "postgres://app:app@"+base)
	if err != nil {
		panic(err)
	}
	n := 0
	name := func(p string) string { n++; return fmt.Sprintf("%s%02d", p, n) }
	row := func(scene, step, result, st string) { fmt.Printf("| %s | %s | %s | %s |\n", scene, step, result, st) }
	fmt.Println("| 渡し方と失敗 | 操作 | クライアントに見える結果 | 2つの表の状態 |")
	fmt.Println("|---|---|---|---|")

	// A
	x := name("a")
	err = e.registerSync(Faults{}, x)
	row("A 同期の口・失敗なし", "登録", short(err), e.state(x))
	x = name("a")
	err = e.registerSync(Faults{SocialFails: true}, x)
	row("A 同期の口・social が失敗", "登録", short(err), e.state(x))
	err = e.registerSync(Faults{}, x)
	row("", "同じ名前でやり直す", short(err), e.state(x))
	x = name("a")
	err = e.registerSync(Faults{CrashAfterSocial: true}, x)
	row("A 同期の口・social の後で account が落ちる", "登録", short(err), e.state(x))
	err = e.registerSync(Faults{}, x)
	row("", "同じ名前でやり直す", short(err), e.state(x))
	x = name("a")
	err = e.registerSyncCompensate(Faults{SocialFails: true}, x, false)
	row("A2 同期の口＋補償（account の行を消す）", "social が失敗", short(err), e.state(x))
	err = e.registerSyncCompensate(Faults{}, x, false)
	row("", "同じ名前でやり直す", short(err), e.state(x))
	x = name("a")
	err = e.registerSyncCompensate(Faults{SocialFails: true}, x, true)
	row("A2 同期の口＋補償・補償も失敗", "social が失敗", short(err), e.state(x))

	// B
	x = name("b")
	err = e.registerTxDirect(Faults{}, x)
	row("B1 同じトランザクション・account の接続で social の表に直接書く", "登録", short(err), e.state(x))
	x = name("b")
	err = e.registerTxFunc(Faults{}, x)
	row("B2 同じトランザクション・social の関数（口）を呼ぶ・失敗なし", "登録", short(err), e.state(x))
	x = name("b")
	err = e.registerTxFunc(Faults{SocialFails: true}, x)
	row("B2 ・social が失敗", "登録", short(err), e.state(x))
	err = e.registerTxFunc(Faults{}, x)
	row("", "同じ名前でやり直す", short(err), e.state(x))
	x = name("b")
	err = e.registerTxFunc(Faults{CrashAfterSocial: true}, x)
	row("B2 ・social の後、commit の前に落ちる", "登録", short(err), e.state(x))

	// C
	x = name("c")
	err = e.registerOutbox(x)
	row("C outbox（知らせ）・失敗なし", "登録", short(err), e.state(x))
	t0 := time.Now()
	d, _ := e.relay(Faults{})
	row("", fmt.Sprintf("relay を1回流す（%d 件配達、%dms）", d, time.Since(t0).Milliseconds()), "—", e.state(x))
	x = name("c")
	err = e.registerOutbox(x)
	row("C ・social が落ちている間に登録", "登録", short(err), e.state(x))
	d, _ = e.relay(Faults{SocialFails: true})
	row("", fmt.Sprintf("relay（social はまだ失敗。配達 %d 件）", d), "—", e.state(x))
	d, _ = e.relay(Faults{})
	row("", fmt.Sprintf("social が戻ってから relay（配達 %d 件）", d), "—", e.state(x))
	x = name("c")
	err = e.registerOutbox(x)
	_, rerr := e.relay(Faults{CrashAfterSocial: true})
	row("C ・social に渡した直後、印を付ける前に relay が落ちる", "relay", short(rerr), e.state(x))
	d, _ = e.relay(Faults{})
	row("", fmt.Sprintf("relay をやり直す（もう一度渡す。配達 %d 件）", d), "—", e.state(x))
	var dup int
	_ = e.admin.QueryRow(ctx, `SELECT count(*) FROM social.profiles WHERE name = $1`, x).Scan(&dup)
	fmt.Fprintf(os.Stderr, "（同じ知らせを2回渡した後のプロフィールの行数: %d）\n", dup)
}

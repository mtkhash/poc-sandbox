// day89 ステップ3: フォローと「鍵を外す」を同時に走らせ、公開アカウントに承認待ちが残る回数を数える。
// SNS の internal の中に置かないと core・pg を import できないので、複製の internal/social/internal/adapter/pg/ に置いて流す（run.sh）
package pg_test

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corefollow "sns-api/internal/social/internal/core/follow"
	"sns-api/internal/social/internal/core/user"

	"sns-api/internal/social/internal/adapter/pg"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type way struct {
	name   string
	follow func(me, to uuid.UUID, meName, toName string) error
	open   func(to uuid.UUID, toName string) error
}

var retries atomic.Int64

func ways(p *pgxpool.Pool) []way {
	fs := &corefollow.Service{Follows: &pg.Follow{Pool: p}, Notify: nopNotify{}}
	us := &user.Service{Users: &pg.User{Pool: p}, Notify: nopNotify{}}
	open := func(to uuid.UUID, n string) error {
		off := false
		_, err := us.Update(ctx, callerOf(to, n), user.Update{IsPrivate: &off})
		return err
	}
	status := func(private bool) string {
		if private {
			return "pending"
		}
		return "accepted"
	}
	one := func(lock string) func(me, to uuid.UUID, a, b string) error {
		return func(me, _ uuid.UUID, _, b string) error {
			_, err := p.Exec(ctx, `INSERT INTO follows (follower_id, followee_id, status)
				SELECT $1, id, CASE WHEN is_private THEN 'pending' ELSE 'accepted' END FROM users WHERE name = $2 `+lock+` ON CONFLICT DO NOTHING`, me, b)
			return err
		}
	}
	const insert = `INSERT INTO follows (follower_id, followee_id, status) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`
	return []way{
		{"今のコード", func(me, _ uuid.UUID, a, b string) error {
			_, err := fs.Follow(ctx, callerOf(me, a), b)
			return err
		}, open},
		{"SQL 1文", one(""), open},
		{"SQL 1文＋FOR SHARE", one("FOR SHARE"), open},
		{"行ロック（読む時に FOR SHARE）", func(me, _ uuid.UUID, _, b string) error {
			return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
				var id uuid.UUID
				var private bool
				if err := tx.QueryRow(ctx, `SELECT id, is_private FROM users WHERE name = $1 FOR SHARE`, b).Scan(&id, &private); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, insert, me, id, status(private))
				return err
			})
		}, open},
		{"集約＋版番号", func(me, _ uuid.UUID, _, b string) error {
			return versioned(p, b, func(tx pgx.Tx, id uuid.UUID, private bool) error {
				_, err := tx.Exec(ctx, insert, me, id, status(private))
				return err
			}, `UPDATE users SET version = version + 1 WHERE id = $1 AND version = $2`)
		}, func(_ uuid.UUID, b string) error {
			return versioned(p, b, func(tx pgx.Tx, id uuid.UUID, _ bool) error {
				_, err := tx.Exec(ctx, `UPDATE follows SET status = 'accepted' WHERE followee_id = $1 AND status = 'pending'`, id)
				return err
			}, `UPDATE users SET version = version + 1, is_private = false WHERE id = $1 AND version = $2`)
		}},
	}
}

// versioned は、読んだ版のままなら書く。変わっていたら読み直してやり直す
func versioned(p *pgxpool.Pool, name string, f func(pgx.Tx, uuid.UUID, bool) error, bump string) error {
	for {
		var id uuid.UUID
		var private bool
		var v int
		if err := p.QueryRow(ctx, `SELECT id, is_private, version FROM users WHERE name = $1`, name).Scan(&id, &private, &v); err != nil {
			return err
		}
		ok := false
		err := pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, bump, id, v)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			ok = true
			return f(tx, id, private)
		})
		if err != nil || ok {
			return err
		}
		retries.Add(1)
	}
}

func TestRace(t *testing.T) {
	p := pool(t)
	ws := ways(p)
	const n = 200
	warm(p)
	fmt.Println("| 方式 | 開始のずれ | 壊れた組 / 200 |\n|---|---|---|")
	for _, w := range ws {
		for _, d := range []time.Duration{0, 250 * time.Microsecond, 500 * time.Microsecond, 750 * time.Microsecond, time.Millisecond, 1500 * time.Microsecond, 2 * time.Millisecond} {
			broken := 0
			for range n {
				bob, bn := mkUser(t, p, "b", true)
				al, an := mkUser(t, p, "a", false)
				start := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					<-start
					for t0 := time.Now(); time.Since(t0) < d; { // sleep は粗いので回して待つ
					}
					if err := w.follow(al, bob, an, bn); err != nil {
						t.Error(err)
					}
				}()
				go func() {
					defer wg.Done()
					<-start
					if err := w.open(bob, bn); err != nil {
						t.Error(err)
					}
				}()
				close(start)
				wg.Wait()
				var st string
				var private bool
				if err := p.QueryRow(ctx, `SELECT f.status, u.is_private FROM follows f JOIN users u ON u.id = f.followee_id WHERE f.follower_id = $1 AND f.followee_id = $2`, al, bob).Scan(&st, &private); err != nil {
					t.Fatal(err)
				}
				if private {
					t.Fatal("鍵が外れていない")
				}
				if st == "pending" {
					broken++
				}
			}
			fmt.Printf("| %s | %v | %d |\n", w.name, d, broken)
		}
	}
}

func warm(p *pgxpool.Pool) {
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { _, _ = p.Exec(ctx, `SELECT pg_sleep(0.05)`) })
	}
	wg.Wait()
}

func TestSpeed(t *testing.T) {
	p := pool(t)
	const n, par = 2000, 16
	warm(p)
	fmt.Println("| 方式 | 1つずつ 中央値 | 同じ人へ 16 並列で 2000 件 | p99 | やり直し |\n|---|---|---|---|---|")
	for _, w := range ways(p) {
		ids := make([]uuid.UUID, n)
		names := make([]string, n)
		for i := range n {
			ids[i], names[i] = mkUser(t, p, "s", false)
		}
		solo, sn := mkUser(t, p, "solo", true)
		hot, hn := mkUser(t, p, "hot", true)
		var one []time.Duration
		for i := range 500 {
			t0 := time.Now()
			if err := w.follow(ids[i], solo, names[i], sn); err != nil {
				t.Fatal(err)
			}
			one = append(one, time.Since(t0))
		}
		slices.Sort(one)
		retries.Store(0)
		lat := make([]time.Duration, n)
		var next atomic.Int64
		var wg sync.WaitGroup
		t0 := time.Now()
		for range par {
			wg.Go(func() {
				for {
					i := int(next.Add(1)) - 1
					if i >= n {
						return
					}
					s := time.Now()
					if err := w.follow(ids[i], hot, names[i], hn); err != nil {
						t.Error(err)
					}
					lat[i] = time.Since(s)
				}
			})
		}
		wg.Wait()
		all := time.Since(t0)
		slices.Sort(lat)
		fmt.Printf("| %s | %v | %v | %v | %d |\n", w.name, one[250].Round(time.Microsecond), all.Round(time.Millisecond), lat[n*99/100].Round(time.Microsecond), retries.Load())
	}
}

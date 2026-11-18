package pg

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/erasure"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HasPassword は、退会の確かめ直しに使う（day60 ステップ2）
func (a *Account) HasPassword(ctx context.Context, id uuid.UUID) (bool, error) {
	var has bool
	err := a.Pool.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM users WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&has)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, account.ErrNotFound
	}
	return has, err
}

// Withdraw は、退会を受け付ける（day60 ステップ2）。入口を閉じるのと、消す依頼を書くのを、同じトランザクションにする
// （閉じたのに依頼が抜ける・依頼だけあって入口が開いている、を起こさない。outbox）
func (a *Account) Withdraw(ctx context.Context, u account.User, now time.Time) error {
	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE users SET deleted_at = $2, token_generation = token_generation + 1 WHERE id = $1 AND deleted_at IS NULL`, u.ID, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return account.ErrNotFound
	}
	for _, q := range []string{
		`UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`,
		`UPDATE api_keys SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`,
	} {
		if _, err := tx.Exec(ctx, q, u.ID, now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO erasures (user_id, name, created_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, u.ID, u.Name, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Erasures は、erasure.Store を満たす（day60 ステップ2）。
// Ledger は、消し終えた人の id を残す台帳（day60 ステップ3）。sns の DB の外（別の DB・別のロール）に置くので、sns を古い dump から戻しても
// 台帳は戻らない。戻した後に、台帳にいて users にもいる人（生き返った人）を消し直す。nil なら台帳を使わない
type Erasures struct {
	Pool   *pgxpool.Pool
	Ledger *pgxpool.Pool
}

func (e *Erasures) Process(ctx context.Context, run func(context.Context, erasure.Job) error) (bool, error) {
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var j erasure.Job
	err = tx.QueryRow(ctx, `SELECT user_id, name, attempts FROM erasures WHERE state = 'pending' ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED`).
		Scan(&j.UserID, &j.Name, &j.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// ほかのモジュールの持ち物。この行のロックを持ったまま呼ぶ（別の台が同じ依頼を同時に始めない）
	rerr := run(ctx, j)
	// 台帳に先に書く（day60 ステップ3）。sns の確定より前にするのは、確定してから台帳に書けないと、戻した時に消し直せない人ができるため。
	// 台帳に書いた後で sns の確定に失敗しても、erasures は pending のままなので、次の回に消し終える（台帳は ON CONFLICT で冪等）
	if rerr == nil && e.Ledger != nil {
		if _, err := e.Ledger.Exec(ctx, `INSERT INTO erased_users (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, j.UserID); err != nil {
			rerr = err
		}
	}
	if rerr != nil {
		_ = tx.Rollback(ctx)
		_, err := e.Pool.Exec(ctx, `UPDATE erasures SET attempts = attempts + 1, last_error = $2 WHERE user_id = $1`, j.UserID, rerr.Error())
		return true, errors.Join(rerr, err)
	}
	// 自分の持ち物。users の行を消すと、認証の表（refresh_tokens・api_keys・identities・totp…）と自分宛ての知らせは CASCADE で消える。
	// 投稿と画像は social が先に消したので、ステップ1の引き金の順の問題（post_media → uploads）は起きない。もう無くても成功
	// 消し終えたら、名前は erasures にも残さない（day60 ステップ3。名前を持つのは、他人宛ての知らせを名前で消す pending の間だけ）
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, j.UserID); err != nil {
		return true, err
	}
	if _, err := tx.Exec(ctx, `UPDATE erasures SET state = 'done', name = NULL, attempts = attempts + 1, last_error = NULL, done_at = clock_timestamp() WHERE user_id = $1`, j.UserID); err != nil {
		return true, err
	}
	return true, tx.Commit(ctx)
}

// Requeue は、台帳にいるのに sns の users にいる人（古い dump から戻して生き返った人）を、erasures に積み直してから入口を閉じる（day60 ステップ3）。
// 戻した dump の users には deleted_at も世代の進みもないので、受け付けの Withdraw と同じく閉じる。
// ロックは erasures → users の順に取る（消す係の Process と同じ順）。初めは users を FOR UPDATE してから erasures に書いていて、
// 2台の api で、片方の積み直し（users → erasures）ともう片方の係（erasures → users）がデッドロックした（PostgreSQL が 1 秒待って片方を止めた）。
// 台帳を毎回全部読むので、人数に比例する。本番なら、戻した後に1回だけ流すか、台帳を時刻で区切って読む
func (e *Erasures) Requeue(ctx context.Context) (int, error) {
	if e.Ledger == nil {
		return 0, nil
	}
	rows, err := e.Ledger.Query(ctx, `SELECT user_id FROM erased_users`)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	rows, err = e.Pool.Query(ctx, `SELECT id, name FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return 0, err
	}
	type back struct {
		id   uuid.UUID
		name string
	}
	bs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (back, error) {
		var b back
		return b, r.Scan(&b.id, &b.name)
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, b := range bs {
		err := pgx.BeginFunc(ctx, e.Pool, func(tx pgx.Tx) error {
			now := time.Now()
			// 戻した dump の erasures には、その人の行がない（受け付けより前の dump）か、pending のまま（受け付けの後・消し終える前の dump）。
			// pending の行に当たった時（係が処理中なら、その確定を待つ）は書き換えない
			tag, err := tx.Exec(ctx, `INSERT INTO erasures (user_id, name, created_at) VALUES ($1, $2, $3)
				ON CONFLICT (user_id) DO UPDATE SET state = 'pending', name = EXCLUDED.name, done_at = NULL, last_error = NULL WHERE erasures.state = 'done'`, b.id, b.name, now)
			if err != nil {
				return err
			}
			n += int(tag.RowsAffected())
			for _, q := range []string{
				`UPDATE users SET deleted_at = $2, token_generation = token_generation + 1 WHERE id = $1 AND deleted_at IS NULL`,
				`UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`,
				`UPDATE api_keys SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`,
			} {
				if _, err := tx.Exec(ctx, q, b.id, now); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

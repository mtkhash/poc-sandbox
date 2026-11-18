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

// Erasures は、erasure.Store を満たす（day60 ステップ2）
type Erasures struct{ Pool *pgxpool.Pool }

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
	if rerr := run(ctx, j); rerr != nil {
		_ = tx.Rollback(ctx)
		_, err := e.Pool.Exec(ctx, `UPDATE erasures SET attempts = attempts + 1, last_error = $2 WHERE user_id = $1`, j.UserID, rerr.Error())
		return true, errors.Join(rerr, err)
	}
	// 自分の持ち物。users の行を消すと、認証の表（refresh_tokens・api_keys・identities・totp…）と自分宛ての知らせは CASCADE で消える。
	// 投稿と画像は social が先に消したので、ステップ1の引き金の順の問題（post_media → uploads）は起きない。もう無くても成功
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, j.UserID); err != nil {
		return true, err
	}
	if _, err := tx.Exec(ctx, `UPDATE erasures SET state = 'done', attempts = attempts + 1, last_error = NULL, done_at = clock_timestamp() WHERE user_id = $1`, j.UserID); err != nil {
		return true, err
	}
	return true, tx.Commit(ctx)
}

// Package pg は、core.Users のアダプター（PostgreSQL）。SQL はここだけ。決まりは持たない（1行ずつの操作だけ）
package pg

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"arch/hexagonal/core"
)

type Users struct{ DB *sql.DB }

func (u *Users) ByEmail(ctx context.Context, email string) (core.User, error) {
	var x core.User
	err := u.DB.QueryRowContext(ctx, `SELECT id, name, email FROM users WHERE lower(email) = $1`, email).Scan(&x.ID, &x.Name, &x.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return core.User{}, core.ErrNotFound
	}
	return x, err
}

func (u *Users) CreateReset(ctx context.Context, h []byte, userID string, exp time.Time) error {
	_, err := u.DB.ExecContext(ctx, `INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, h, userID, exp)
	return err
}

func (u *Users) Atomically(ctx context.Context, f func(core.Tx) error) error {
	tx, err := u.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(&txn{ctx: ctx, tx: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

type txn struct {
	ctx context.Context
	tx  *sql.Tx
}

func (t *txn) UseReset(h []byte, now time.Time) (string, bool, error) {
	var id string
	err := t.tx.QueryRowContext(t.ctx, `UPDATE password_resets SET used_at = $2 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2 RETURNING user_id`, h, now).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

func (t *txn) SetPassword(id, hash string) (core.User, error) {
	x := core.User{ID: id}
	err := t.tx.QueryRowContext(t.ctx, `UPDATE users SET password_hash = $2 WHERE id = $1 RETURNING name, email`, id, hash).Scan(&x.Name, &x.Email)
	return x, err
}

func (t *txn) BumpGeneration(id string) error {
	_, err := t.tx.ExecContext(t.ctx, `UPDATE users SET token_generation = token_generation + 1 WHERE id = $1`, id)
	return err
}

func (t *txn) ExpireOtherResets(id string, now time.Time) error {
	_, err := t.tx.ExecContext(t.ctx, `UPDATE password_resets SET used_at = $2 WHERE user_id = $1 AND used_at IS NULL`, id, now)
	return err
}

func (t *txn) RevokeRefreshTokens(id string, now time.Time) error {
	_, err := t.tx.ExecContext(t.ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now)
	return err
}

func (t *txn) RevokeAPIKeys(id string, now time.Time) (int64, error) {
	res, err := t.tx.ExecContext(t.ctx, `UPDATE api_keys SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

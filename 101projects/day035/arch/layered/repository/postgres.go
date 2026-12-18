package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Postgres struct{ DB *sql.DB }

func (p *Postgres) UserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := p.DB.QueryRowContext(ctx, `SELECT id, name, email FROM users WHERE lower(email) = $1`, email).Scan(&u.ID, &u.Name, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (p *Postgres) CreateReset(ctx context.Context, tokenHash []byte, userID string, expires time.Time) error {
	_, err := p.DB.ExecContext(ctx, `INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expires)
	return err
}

func (p *Postgres) UseReset(ctx context.Context, tokenHash []byte, passwordHash string, now time.Time) (UsedReset, error) {
	tx, err := p.DB.BeginTx(ctx, nil)
	if err != nil {
		return UsedReset{}, err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `UPDATE password_resets SET used_at = $2 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2 RETURNING user_id`, tokenHash, now).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return UsedReset{}, ErrInvalid
	}
	if err != nil {
		return UsedReset{}, err
	}
	var u User
	u.ID = id
	if err := tx.QueryRowContext(ctx, `UPDATE users SET password_hash = $2, token_generation = token_generation + 1 WHERE id = $1 RETURNING name, email`, id, passwordHash).Scan(&u.Name, &u.Email); err != nil {
		return UsedReset{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE password_resets SET used_at = $2 WHERE user_id = $1 AND used_at IS NULL`, id, now); err != nil {
		return UsedReset{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now); err != nil {
		return UsedReset{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE api_keys SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now)
	if err != nil {
		return UsedReset{}, err
	}
	n, _ := res.RowsAffected()
	return UsedReset{User: u, RevokedAPIKeys: n}, tx.Commit()
}

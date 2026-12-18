package resetpw

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type pg struct{ db *sql.DB }

// New は、本番の組み立て
func New(db *sql.DB, mail Mailer, pwned Pwned, limiter Limiter, appURL string, hash func(string) (string, error)) *Feature {
	return &Feature{db: &pg{db}, mail: mail, pwned: pwned, limiter: limiter, clock: realClock{}, appURL: appURL,
		async: func(f func()) { go f() }, hash: hash}
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (p *pg) userByEmail(ctx context.Context, email string) (user, error) {
	var u user
	err := p.db.QueryRowContext(ctx, `SELECT id, name, email FROM users WHERE lower(email) = $1`, email).Scan(&u.id, &u.name, &u.email)
	if errors.Is(err, sql.ErrNoRows) {
		return user{}, errNotFound
	}
	return u, err
}

func (p *pg) createReset(ctx context.Context, h []byte, userID string, exp time.Time) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, h, userID, exp)
	return err
}

func (p *pg) atomically(ctx context.Context, f func(tx) error) error {
	t, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer t.Rollback()
	if err := f(&pgTx{ctx, t}); err != nil {
		return err
	}
	return t.Commit()
}

type pgTx struct {
	ctx context.Context
	tx  *sql.Tx
}

func (t *pgTx) useReset(h []byte, now time.Time) (string, bool, error) {
	var id string
	err := t.tx.QueryRowContext(t.ctx, `UPDATE password_resets SET used_at = $2 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2 RETURNING user_id`, h, now).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

func (t *pgTx) setPassword(id, hash string) (user, error) {
	u := user{id: id}
	err := t.tx.QueryRowContext(t.ctx, `UPDATE users SET password_hash = $2 WHERE id = $1 RETURNING name, email`, id, hash).Scan(&u.name, &u.email)
	return u, err
}

func (t *pgTx) bumpGeneration(id string) error {
	_, err := t.tx.ExecContext(t.ctx, `UPDATE users SET token_generation = token_generation + 1 WHERE id = $1`, id)
	return err
}

func (t *pgTx) expireOtherResets(id string, now time.Time) error {
	_, err := t.tx.ExecContext(t.ctx, `UPDATE password_resets SET used_at = $2 WHERE user_id = $1 AND used_at IS NULL`, id, now)
	return err
}

func (t *pgTx) revokeRefreshTokens(id string, now time.Time) error {
	_, err := t.tx.ExecContext(t.ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now)
	return err
}

func (t *pgTx) revokeAPIKeys(id string, now time.Time) (int64, error) {
	res, err := t.tx.ExecContext(t.ctx, `UPDATE api_keys SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

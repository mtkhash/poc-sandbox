package pg

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/account/internal/core/verify"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Verify は、verify.Emails を満たす
type Verify struct{ Pool *pgxpool.Pool }

func (v *Verify) OwnerOf(ctx context.Context, email string) (verify.User, error) {
	var u verify.User
	err := v.Pool.QueryRow(ctx, `SELECT id, name FROM users WHERE lower(email) = $1 AND deleted_at IS NULL`, email).Scan(&u.ID, &u.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return verify.User{}, verify.ErrNotFound
	}
	return u, err
}

// CreateVerification は、確認待ちを作る。その人の前の確認待ちは、同じ1つの文で使えなくする
func (v *Verify) CreateVerification(ctx context.Context, tokenHash []byte, userID uuid.UUID, email string, expires, now time.Time) error {
	_, err := v.Pool.Exec(ctx, `WITH old AS (UPDATE email_verifications SET used_at = $5 WHERE user_id = $2 AND used_at IS NULL)
		INSERT INTO email_verifications (token_hash, user_id, email, expires_at) VALUES ($1, $2, $3, $4)`, tokenHash, userID, email, expires, now)
	return err
}

func (v *Verify) Mine(ctx context.Context, userID uuid.UUID, now time.Time) (string, string, error) {
	var email, pending string
	err := v.Pool.QueryRow(ctx, `SELECT COALESCE(u.email, ''), COALESCE((
		SELECT v.email FROM email_verifications v
		 WHERE v.user_id = u.id AND v.used_at IS NULL AND v.expires_at > $2 ORDER BY v.created_at DESC LIMIT 1), '')
		FROM users u WHERE u.id = $1`, userID, now).Scan(&email, &pending)
	return email, pending, err
}

func (v *Verify) Atomically(ctx context.Context, f func(verify.Tx) error) error {
	tx, err := v.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := f(&verifyTx{ctx: ctx, tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type verifyTx struct {
	ctx context.Context
	tx  pgx.Tx
}

func (t *verifyTx) UseVerification(tokenHash []byte, userID uuid.UUID, now time.Time) (string, bool, error) {
	var email string
	err := t.tx.QueryRow(t.ctx, `UPDATE email_verifications SET used_at = $3
		WHERE token_hash = $1 AND user_id = $2 AND used_at IS NULL AND expires_at > $3 RETURNING email`, tokenHash, userID, now).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return email, err == nil, err
}

func (t *verifyTx) SetEmail(userID uuid.UUID, email string) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE users SET email = $2 WHERE id = $1`, userID, email)
	if isUnique(err, "users_email") {
		return verify.ErrEmailTaken
	}
	return err
}

func (t *verifyTx) ExpireVerifications(userID uuid.UUID, now time.Time) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE email_verifications SET used_at = $2 WHERE user_id = $1 AND used_at IS NULL`, userID, now)
	return err
}

package pg

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/account/internal/core/reset"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Reset は、reset.Users を満たす
type Reset struct{ Pool *pgxpool.Pool }

func (r *Reset) ByEmail(ctx context.Context, email string) (reset.User, error) {
	var u reset.User
	err := r.Pool.QueryRow(ctx, `SELECT id, name, email FROM users WHERE lower(email) = $1 AND deleted_at IS NULL`, email).Scan(&u.ID, &u.Name, &u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return reset.User{}, reset.ErrNotFound
	}
	return u, err
}

func (r *Reset) CreateReset(ctx context.Context, tokenHash []byte, userID uuid.UUID, expires time.Time) error {
	_, err := r.Pool.Exec(ctx, `INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expires)
	return err
}

func (r *Reset) Atomically(ctx context.Context, f func(reset.Tx) error) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := f(&resetTx{ctx: ctx, tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type resetTx struct {
	ctx context.Context
	tx  pgx.Tx
}

// UseReset は、「期限内で、まだ使っていない」行だけを使用済みにする（UPDATE ... WHERE used_at IS NULL）。同じリンクを同時に2回送っても、
// 行のロックで片方だけが行を得る（先に見てから書く形にすると、2つとも「未使用」を見て両方通りうる）
func (t *resetTx) UseReset(tokenHash []byte, now time.Time) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := t.tx.QueryRow(t.ctx, `UPDATE password_resets SET used_at = $2 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2 RETURNING user_id`, tokenHash, now).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

func (t *resetTx) SetPassword(id uuid.UUID, passwordHash string) (reset.User, error) {
	u := reset.User{ID: id}
	err := t.tx.QueryRow(t.ctx, `UPDATE users SET password_hash = $2 WHERE id = $1 RETURNING name, email`, id, passwordHash).Scan(&u.Name, &u.Email)
	return u, err
}

func (t *resetTx) BumpGeneration(id uuid.UUID) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE users SET token_generation = token_generation + 1 WHERE id = $1`, id)
	return err
}

func (t *resetTx) ExpireOtherResets(id uuid.UUID, now time.Time) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE password_resets SET used_at = $2 WHERE user_id = $1 AND used_at IS NULL`, id, now)
	return err
}

func (t *resetTx) RevokeRefreshTokens(id uuid.UUID, now time.Time) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now)
	return err
}

func (t *resetTx) RevokeAPIKeys(id uuid.UUID, now time.Time) (int64, error) {
	tag, err := t.tx.Exec(t.ctx, `UPDATE api_keys SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now)
	return tag.RowsAffected(), err
}

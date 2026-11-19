package pg

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/account/internal/core/mfa"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MFA は、mfa.Store を満たす
type MFA struct{ Pool *pgxpool.Pool }

func (m *MFA) Get(ctx context.Context, id uuid.UUID) (mfa.Cred, bool, error) {
	var c mfa.Cred
	var confirmed *time.Time
	err := m.Pool.QueryRow(ctx, `SELECT secret_enc, confirmed_at, last_step FROM totp_credentials WHERE user_id = $1`, id).Scan(&c.Secret, &confirmed, &c.LastStep)
	if errors.Is(err, pgx.ErrNoRows) {
		return mfa.Cred{}, false, nil
	}
	c.Confirmed = confirmed != nil
	return c, err == nil, err
}

// SavePending は、確認前のものを置き換える。確認済みの行は WHERE で外れ、0 行になる
func (m *MFA) SavePending(ctx context.Context, id uuid.UUID, enc []byte) error {
	tag, err := m.Pool.Exec(ctx, `INSERT INTO totp_credentials (user_id, secret_enc) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET secret_enc = EXCLUDED.secret_enc, last_step = 0, created_at = now()
		WHERE totp_credentials.confirmed_at IS NULL`, id, enc)
	if err == nil && tag.RowsAffected() == 0 {
		return mfa.ErrAlreadyEnabled
	}
	return err
}

func (m *MFA) Confirm(ctx context.Context, id uuid.UUID, step int64, recovery [][]byte, now time.Time) error {
	tx, err := m.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE totp_credentials SET confirmed_at = $2, last_step = $3 WHERE user_id = $1 AND confirmed_at IS NULL`, id, now, step)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return mfa.ErrAlreadyEnabled
	}
	if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, id); err != nil {
		return err
	}
	for _, h := range recovery {
		if _, err := tx.Exec(ctx, `INSERT INTO recovery_codes (user_id, code_hash) VALUES ($1, $2)`, id, h); err != nil {
			return err
		}
	}
	// ほかのログインを止める（day60 ステップ6）。パスワードのリセット（reset.go）と同じ2つ: 世代を進めて JWT を次の要求から断り、
	// リフレッシュトークンの鎖を全部止める。有効にした画面には、この後で新しい組を渡す（httpapi）。API キーは止めない
	if _, err := tx.Exec(ctx, `UPDATE users SET token_generation = token_generation + 1 WHERE id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Advance は、1 つの UPDATE で「last_step が小さい時だけ進める」。同じコードを同時に 2 回送っても、通るのは 1 回
func (m *MFA) Advance(ctx context.Context, id uuid.UUID, step int64) (bool, error) {
	tag, err := m.Pool.Exec(ctx, `UPDATE totp_credentials SET last_step = $2 WHERE user_id = $1 AND confirmed_at IS NOT NULL AND last_step < $2`, id, step)
	return tag.RowsAffected() == 1, err
}

func (m *MFA) UseRecovery(ctx context.Context, id uuid.UUID, hash []byte, now time.Time) (bool, error) {
	tag, err := m.Pool.Exec(ctx, `UPDATE recovery_codes SET used_at = $3 WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL`, id, hash, now)
	return tag.RowsAffected() == 1, err
}

func (m *MFA) RecoveryLeft(ctx context.Context, id uuid.UUID) (int, error) {
	var n int
	err := m.Pool.QueryRow(ctx, `SELECT count(*) FROM recovery_codes WHERE user_id = $1 AND used_at IS NULL`, id).Scan(&n)
	return n, err
}

func (m *MFA) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := m.Pool.Exec(ctx, `WITH r AS (DELETE FROM recovery_codes WHERE user_id = $1) DELETE FROM totp_credentials WHERE user_id = $1`, id)
	return err
}

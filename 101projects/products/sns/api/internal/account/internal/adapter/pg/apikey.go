package pg

import (
	"context"
	"errors"

	"sns-api/internal/account/internal/core/apikey"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// APIKey は、apikey.Keys を満たす。キーから持ち主を引く Owner は、認証のミドルウェアが account の口を通して呼ぶ（day36。前は package main の SQL）
type APIKey struct{ Pool *pgxpool.Pool }

const apiKeyColumns = `id, name, prefix, scopes, created_at, last_used_at, revoked_at`

func scanAPIKey(row pgx.CollectableRow) (apikey.Key, error) {
	var k apikey.Key
	err := row.Scan(&k.ID, &k.Name, &k.Prefix, &k.Scopes, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	k.CreatedAt = k.CreatedAt.UTC()
	return k, err
}

func (a *APIKey) Create(ctx context.Context, user uuid.UUID, name, prefix string, hash []byte, scopes []string) (apikey.Key, error) {
	rows, err := a.Pool.Query(ctx,
		`INSERT INTO api_keys (user_id, name, prefix, key_hash, scopes) VALUES ($1, $2, $3, $4, $5) RETURNING `+apiKeyColumns,
		user, name, prefix, hash, scopes)
	if err != nil {
		return apikey.Key{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanAPIKey)
}

func (a *APIKey) List(ctx context.Context, user uuid.UUID) ([]apikey.Key, error) {
	rows, err := a.Pool.Query(ctx, `SELECT `+apiKeyColumns+` FROM api_keys WHERE user_id = $1 ORDER BY id DESC`, user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAPIKey)
}

func (a *APIKey) Revoke(ctx context.Context, user, id uuid.UUID) error {
	tag, err := a.Pool.Exec(ctx,
		`UPDATE api_keys SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1 AND user_id = $2`, id, user)
	if err == nil && tag.RowsAffected() == 0 {
		return apikey.ErrNotFound
	}
	return err
}

// Owner は、キーのハッシュから持ち主と範囲を引く。使った時刻は、1分より古い時だけ書く
// （毎回書くと、読むだけのリクエストのたびに行を書き換えることになる）
func (a *APIKey) Owner(ctx context.Context, hash []byte) (apikey.Owner, error) {
	var stale bool
	var o apikey.Owner
	err := a.Pool.QueryRow(ctx, `
		SELECT k.id, u.id, u.name, k.scopes, k.last_used_at IS NULL OR k.last_used_at < now() - interval '1 minute'
		FROM api_keys k JOIN users u ON u.id = k.user_id
		WHERE k.key_hash = $1 AND k.revoked_at IS NULL`, hash).Scan(&o.KeyID, &o.UserID, &o.Name, &o.Scopes, &stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return apikey.Owner{}, apikey.ErrInvalid
	}
	if err != nil {
		return apikey.Owner{}, err
	}
	if stale {
		if _, err := a.Pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, o.KeyID); err != nil {
			return apikey.Owner{}, err
		}
	}
	return o, nil
}

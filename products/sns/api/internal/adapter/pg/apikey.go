package pg

import (
	"context"

	"sns-api/internal/core/apikey"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// APIKey は、apikey.Keys を満たす。キーから持ち主を引く側（認証のミドルウェア）は package main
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

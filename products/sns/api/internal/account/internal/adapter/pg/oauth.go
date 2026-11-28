package pg

import (
	"context"
	"errors"

	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/oauth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OAuth は、oauth.Store と oauth.Registry を満たす（day68 ステップ2）
type OAuth struct{ Pool *pgxpool.Pool }

func (o *OAuth) Create(ctx context.Context, c oauth.Client, appType string) error {
	_, err := o.Pool.Exec(ctx, `INSERT INTO oauth_clients (client_id, client_name, redirect_uris, application_type) VALUES ($1, $2, $3, $4)`,
		c.ID, c.Name, c.RedirectURIs, appType)
	return err
}

func (o *OAuth) Lookup(ctx context.Context, id string) (oauth.Client, error) {
	c := oauth.Client{ID: id}
	err := o.Pool.QueryRow(ctx, `SELECT client_name, redirect_uris FROM oauth_clients WHERE client_id = $1`, id).Scan(&c.Name, &c.RedirectURIs)
	if errors.Is(err, pgx.ErrNoRows) {
		return oauth.Client{}, oauth.ErrUnknownClient
	}
	return c, err
}

func (o *OAuth) SaveCode(ctx context.Context, c oauth.Code) error {
	_, err := o.Pool.Exec(ctx, `
		INSERT INTO oauth_codes (code_hash, family_id, client_id, redirect_uri, code_challenge, resource, scopes, user_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		c.Hash, c.Family, c.ClientID, c.RedirectURI, c.Challenge, c.Resource, c.Scopes, c.UserID, c.ExpiresAt)
	return err
}

const codeColumns = `family_id, client_id, redirect_uri, code_challenge, resource, scopes, user_id, expires_at`

// UseCode は、まだ使っていない行にだけ印を付ける。同時に 2 つ来ても、UPDATE が通るのは 1 つだけ（行の鍵で順になる）
func (o *OAuth) UseCode(ctx context.Context, hash []byte) (oauth.Code, bool, error) {
	c := oauth.Code{Hash: hash}
	scan := func(row pgx.Row) error {
		return row.Scan(&c.Family, &c.ClientID, &c.RedirectURI, &c.Challenge, &c.Resource, &c.Scopes, &c.UserID, &c.ExpiresAt)
	}
	err := scan(o.Pool.QueryRow(ctx, `UPDATE oauth_codes SET used_at = now() WHERE code_hash = $1 AND used_at IS NULL RETURNING `+codeColumns, hash))
	if err == nil {
		return c, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return oauth.Code{}, false, err
	}
	err = scan(o.Pool.QueryRow(ctx, `SELECT `+codeColumns+` FROM oauth_codes WHERE code_hash = $1`, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		return oauth.Code{}, false, oauth.ErrNotFound
	}
	return c, true, err
}

func (o *OAuth) SaveRefresh(ctx context.Context, r oauth.Refresh) error {
	_, err := o.Pool.Exec(ctx, `
		INSERT INTO oauth_refresh_tokens (token_hash, family_id, client_id, resource, scopes, user_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		r.Hash, r.Family, r.ClientID, r.Resource, r.Scopes, r.UserID, r.ExpiresAt)
	return err
}

const refreshColumns = `family_id, client_id, resource, scopes, user_id, expires_at`

func (o *OAuth) UseRefresh(ctx context.Context, hash []byte) (oauth.Refresh, bool, error) {
	r := oauth.Refresh{Hash: hash}
	scan := func(row pgx.Row) error {
		return row.Scan(&r.Family, &r.ClientID, &r.Resource, &r.Scopes, &r.UserID, &r.ExpiresAt)
	}
	err := scan(o.Pool.QueryRow(ctx, `UPDATE oauth_refresh_tokens SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND revoked_at IS NULL RETURNING `+refreshColumns, hash))
	if err == nil {
		return r, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return oauth.Refresh{}, false, err
	}
	err = scan(o.Pool.QueryRow(ctx, `SELECT `+refreshColumns+` FROM oauth_refresh_tokens WHERE token_hash = $1`, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		return oauth.Refresh{}, false, oauth.ErrNotFound
	}
	return r, true, err
}

func (o *OAuth) RevokeFamily(ctx context.Context, family uuid.UUID) error {
	_, err := o.Pool.Exec(ctx, `UPDATE oauth_refresh_tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE family_id = $1`, family)
	return err
}

// UserName は、/v2 に OAuth のトークンで来た人の名前（day68 ステップ3）。消された人は ErrNotFound（account の ErrUserGone）
func (o *OAuth) UserName(ctx context.Context, id uuid.UUID) (string, error) {
	var name string
	err := o.Pool.QueryRow(ctx, `SELECT name FROM users WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", account.ErrNotFound
	}
	return name, err
}

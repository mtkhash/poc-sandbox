package main

// API キー（day27 ステップ1）。外の利用者（自分のスクリプト・他社のシステム）が、本人の代わりに呼ぶための長く使う印。
// JWT（5分）と違い、期限を置かず、取り消せばその次のリクエストから使えない。代わりに、来るたびに DB を引く

import (
	"context"
	"errors"
	"slices"

	"sns-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// apiKeyPrefix は、キーの頭に付ける印。JWT（eyJ で始まる）と見分け、漏れた時に secret scanning などで見つけやすくする
const apiKeyPrefix = "sns_"

var errKeyInvalid = errors.New("API キーが正しくありません（取り消された・知らないキー）")

// errWrongEntry は、入口に合わない印（内部の口に API キー・/v1 に JWT）
var errWrongEntry = errors.New("この入口では使えない印です")

// newAPIKey は、印＋32バイトのランダムな値。DB には SHA-256 と、一覧で見分けるための先頭だけを置く
func newAPIKey() (key, prefix string, hash []byte) {
	raw, _ := newToken()
	key = apiKeyPrefix + raw
	return key, key[:len(apiKeyPrefix)+8], hashToken(key)
}

// ---- DB ----

const apiKeyColumns = `id, name, prefix, scopes, created_at, last_used_at, revoked_at`

func scanAPIKey(row pgx.CollectableRow) (oapi.ApiKey, error) {
	var k oapi.ApiKey
	var scopes []string
	err := row.Scan(&k.Id, &k.Name, &k.Prefix, &scopes, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	for _, s := range scopes {
		k.Scopes = append(k.Scopes, oapi.ApiKeyScope(s))
	}
	k.CreatedAt = k.CreatedAt.UTC()
	return k, err
}

func (s *store) createAPIKey(ctx context.Context, user uuid.UUID, name, prefix string, hash []byte, scopes []string) (oapi.ApiKey, error) {
	rows, err := s.pool.Query(ctx,
		`INSERT INTO api_keys (user_id, name, prefix, key_hash, scopes) VALUES ($1, $2, $3, $4, $5) RETURNING `+apiKeyColumns,
		user, name, prefix, hash, scopes)
	if err != nil {
		return oapi.ApiKey{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanAPIKey)
}

func (s *store) apiKeys(ctx context.Context, user uuid.UUID) ([]oapi.ApiKey, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+apiKeyColumns+` FROM api_keys WHERE user_id = $1 ORDER BY id DESC`, user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAPIKey)
}

// revokeAPIKey は、自分のキーだけ取り消す。他人のキーの id は、ないものと同じ 404
func (s *store) revokeAPIKey(ctx context.Context, user, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE api_keys SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1 AND user_id = $2`, id, user)
	if err == nil && tag.RowsAffected() == 0 {
		return errNotFound
	}
	return err
}

// apiKeyPrincipal は、キーのハッシュから持ち主と範囲を引く。使った時刻は、1分より古い時だけ書く
// （毎回書くと、読むだけのリクエストのたびに行を書き換えることになる）
func (s *store) apiKeyPrincipal(ctx context.Context, hash []byte) (principal, error) {
	var keyID uuid.UUID
	var stale bool
	p := principal{viaKey: true}
	err := s.pool.QueryRow(ctx, `
		SELECT k.id, u.id, u.name, k.scopes, k.last_used_at IS NULL OR k.last_used_at < now() - interval '1 minute'
		FROM api_keys k JOIN users u ON u.id = k.user_id
		WHERE k.key_hash = $1 AND k.revoked_at IS NULL`, hash).Scan(&keyID, &p.id, &p.name, &p.scopes, &stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return principal{}, errKeyInvalid
	}
	if err != nil {
		return principal{}, err
	}
	if stale {
		if _, err := s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, keyID); err != nil {
			return principal{}, err
		}
	}
	return p, nil
}

// ---- ハンドラー（本人の JWT だけ。仕様の security で API キーを断る） ----

func (s *server) ListApiKeys(ctx context.Context, _ oapi.ListApiKeysRequestObject) (oapi.ListApiKeysResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.ListApiKeys401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	keys, err := s.store.apiKeys(ctx, p.id)
	if err != nil {
		return nil, err
	}
	return oapi.ListApiKeys200JSONResponse(keys), nil
}

func (s *server) CreateApiKey(ctx context.Context, req oapi.CreateApiKeyRequestObject) (oapi.CreateApiKeyResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.CreateApiKey401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	var scopes []string
	for _, sc := range req.Body.Scopes {
		scopes = append(scopes, string(sc))
	}
	slices.Sort(scopes)
	key, prefix, hash := newAPIKey()
	k, err := s.store.createAPIKey(ctx, p.id, req.Body.Name, prefix, hash, scopes)
	if err != nil {
		return nil, err
	}
	return oapi.CreateApiKey201JSONResponse{
		Id: k.Id, Name: k.Name, Prefix: k.Prefix, Scopes: k.Scopes, CreatedAt: k.CreatedAt,
		LastUsedAt: k.LastUsedAt, RevokedAt: k.RevokedAt, Key: key,
	}, nil
}

func (s *server) RevokeApiKey(ctx context.Context, req oapi.RevokeApiKeyRequestObject) (oapi.RevokeApiKeyResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.RevokeApiKey401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = s.store.revokeAPIKey(ctx, p.id, req.KeyId)
	if errors.Is(err, errNotFound) {
		return oapi.RevokeApiKey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その API キーはありません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.RevokeApiKey204Response{}, nil
}

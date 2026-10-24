package main

// API キー（day27 ステップ1）。外の利用者（自分のスクリプト・他社のシステム）が、本人の代わりに呼ぶための長く使う印。
// JWT（5分）と違い、期限を置かず、取り消せばその次のリクエストから使えない。代わりに、来るたびに DB を引く

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var errKeyInvalid = errors.New("API キーが正しくありません（取り消された・知らないキー）")

// errWrongEntry は、入口に合わない印（内部の口に API キー・/v1 に JWT）
var errWrongEntry = errors.New("この入口では使えない印です")

// ---- DB ----

const apiKeyColumns = `id, name, prefix, scopes, created_at, last_used_at, revoked_at`

// apiKeyPrincipal は、キーのハッシュから持ち主と範囲を引く。使った時刻は、1分より古い時だけ書く
// （毎回書くと、読むだけのリクエストのたびに行を書き換えることになる）
func (s *store) apiKeyPrincipal(ctx context.Context, hash []byte) (principal, error) {
	var stale bool
	p := principal{viaKey: true}
	err := s.pool.QueryRow(ctx, `
		SELECT k.id, u.id, u.name, k.scopes, k.last_used_at IS NULL OR k.last_used_at < now() - interval '1 minute'
		FROM api_keys k JOIN users u ON u.id = k.user_id
		WHERE k.key_hash = $1 AND k.revoked_at IS NULL`, hash).Scan(&p.keyID, &p.id, &p.name, &p.scopes, &stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return principal{}, errKeyInvalid
	}
	if err != nil {
		return principal{}, err
	}
	if stale {
		if _, err := s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, p.keyID); err != nil {
			return principal{}, err
		}
	}
	return p, nil
}

// ---- ハンドラー（本人の JWT だけ。仕様の security で API キーを断る） ----

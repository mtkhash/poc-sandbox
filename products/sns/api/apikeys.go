package main

// API キー（day27 ステップ1）。外の利用者（自分のスクリプト・他社のシステム）が、本人の代わりに呼ぶための長く使う印。
// JWT（5分）と違い、期限を置かず、取り消せばその次のリクエストから使えない。代わりに、来るたびに DB を引く。
// 引く SQL は account のモジュールにある（day36）。ここは「誰か」の形に直すだけ

import (
	"context"
	"errors"

	"sns-api/internal/account"
)

var errKeyInvalid = errors.New("API キーが正しくありません（取り消された・知らないキー）")

// errWrongEntry は、入口に合わない印（内部の口に API キー・/v1 に JWT）
var errWrongEntry = errors.New("この入口では使えない印です")

func (s *store) apiKeyPrincipal(ctx context.Context, raw string) (principal, error) {
	o, err := s.acc.AuthenticateKey(ctx, raw)
	if errors.Is(err, account.ErrKeyInvalid) {
		return principal{}, errKeyInvalid
	}
	if err != nil {
		return principal{}, err
	}
	return principal{keyID: o.KeyID, id: o.UserID, name: o.Name, scopes: o.Scopes, viaKey: true}, nil
}

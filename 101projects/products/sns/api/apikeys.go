package main

// API キー（day27 ステップ1）。外の利用者（自分のスクリプト・他社のシステム）が、本人の代わりに呼ぶための長く使う印。
// JWT（5分）と違い、期限を置かず、取り消せばその次のリクエストから使えない。代わりに、来るたびに DB を引く。
// 引く SQL は account のモジュールにある（day36）。ここは「誰か」の形に直すだけ

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"sns-api/internal/account"

	"github.com/google/uuid"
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

// oauthPrincipal は、/v2 に来た OAuth のトークンの持ち主（day68 ステップ3）。
// 回数の制限のバケツは「クライアント × 利用者」ごと（keyID に入れる）。API キーは「ある利用者がある用途に発行した 1 本」なので、
// OAuth で同じ単位は「ある利用者がある client に出した許可」。actor（sns-mcp）ごとにすると、MCP を通る全員が 1 つのバケツを分け合う
func (s *store) oauthPrincipal(ctx context.Context, raw string) (principal, error) {
	c, err := s.acc.AuthenticateOAuth(ctx, raw)
	if errors.Is(err, account.ErrOAuthTokenInvalid) {
		return principal{}, fmt.Errorf("%w: %w", errTokenInvalid, err)
	}
	if err != nil {
		return principal{}, err
	}
	slog.InfoContext(ctx, "v2 oauth", "user", c.Name, "client", c.ClientID, "act", c.Actor, "scope", strings.Join(c.Scopes, " "))
	return principal{id: c.UserID, name: c.Name, scopes: c.Scopes, viaKey: true, viaOAuth: true, oauthClient: c.ClientID, actor: c.Actor,
		keyID: uuid.NewSHA1(oauthBucketNS, []byte(c.ClientID+"\x00"+c.UserID.String())), exp: c.ExpiresAt}, nil
}

// oauthBucketNS は、OAuth のバケツの ID を作る名前空間（API キーの id と重ならないように）
var oauthBucketNS = uuid.MustParse("6f2f4c1e-68a3-4b3e-9d68-000000000068")

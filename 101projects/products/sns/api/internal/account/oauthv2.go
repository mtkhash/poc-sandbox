package account

// /v2 が受ける OAuth のトークン（day68 ステップ3）。MCP サーバーが交換で受け取った、aud=/v2 のトークンだけを通す。
// aud=MCP のトークン（利用者がクライアントに渡したもの）をそのまま /v2 に送っても、ここで断る（token passthrough を受けない側の守り）

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"sns-api/internal/account/internal/adapter/oauthjwt"

	"github.com/google/uuid"
)

type v2Tokens struct {
	verifier oauthjwt.Bound
	audience string
	users    interface {
		UserName(ctx context.Context, id uuid.UUID) (string, error)
	}
}

// OAuthCaller は、/v2 に OAuth のトークンで来た人。Actor は代わりに呼んでいるもの（act.sub）
type OAuthCaller struct {
	UserID          uuid.UUID
	Name            string
	Scopes          []string
	ClientID, Actor string
	ExpiresAt       time.Time
}

// ErrOAuthTokenInvalid は、署名・期限・宛先のどれかが合わない（401）
var ErrOAuthTokenInvalid = errors.New("OAuth のトークンが正しくありません")

// IsOAuthToken は、Bearer が OAuth のアクセストークン（typ: at+jwt）の形か。署名はまだ見ない
func IsOAuthToken(raw string) bool { return oauthjwt.IsAccessToken(raw) }

// AuthenticateOAuth は、/v2 に来た OAuth のトークンを確かめる。設定がなければ ErrOAuthTokenInvalid
func (m *Module) AuthenticateOAuth(ctx context.Context, raw string) (OAuthCaller, error) {
	if m.v2 == nil {
		return OAuthCaller{}, fmt.Errorf("%w: OAuth のトークンは受けていません", ErrOAuthTokenInvalid)
	}
	c, err := m.v2.verifier.Verify(raw)
	if err != nil {
		return OAuthCaller{}, fmt.Errorf("%w: %w", ErrOAuthTokenInvalid, err)
	}
	if c.Audience != m.v2.audience {
		return OAuthCaller{}, fmt.Errorf("%w: このトークンの宛先は %s です（/v2 は %s 宛てだけ受けます）", ErrOAuthTokenInvalid, c.Audience, m.v2.audience)
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return OAuthCaller{}, ErrOAuthTokenInvalid
	}
	// 名前を引く（知らせ・作り置きの消しに要る）。消された利用者はここで断る（API キーと同じく、来るたびに DB を 1 回）
	name, err := m.v2.users.UserName(ctx, id)
	if errors.Is(err, ErrUserGone) {
		return OAuthCaller{}, fmt.Errorf("%w: 利用者がいません", ErrOAuthTokenInvalid)
	}
	if err != nil {
		return OAuthCaller{}, err
	}
	return OAuthCaller{UserID: id, Name: name, Scopes: strings.Fields(c.Scope), ClientID: c.ClientID, Actor: c.Actor, ExpiresAt: c.ExpiresAt}, nil
}

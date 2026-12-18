package oauth

// トークンの交換（RFC 8693。day68 ステップ3）。
//
// MCP サーバーは、受け取ったトークン（aud=MCP）を /v2 に渡してはいけない（MCP の仕様。token passthrough の禁止）。
// 代わりに、自分の身元（事前に登録した秘密）と受け取ったトークンを AS に出し、/v2 宛ての短いトークンに替えてもらう。
//
//	誰が頼めるか : 事前に登録した confidential クライアント（Exchangers）だけ。DCR・CIMD の公開クライアントは断る
//	何を替えるか : そのクライアントが持ち主の宛先（Resources）のトークンだけ。sns-mcp は MCP サーバー宛てのものだけ替えられる
//	何を出すか   : aud=/v2、5 分、scope は元以下、act={sub: 頼んだクライアント}、refresh なし

import (
	"crypto/sha256"
	"crypto/subtle"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	GrantTokenExchange   = "urn:ietf:params:oauth:grant-type:token-exchange"
	TokenTypeAccessToken = "urn:ietf:params:oauth:token-type:access_token"
	ExchangeTTL          = 5 * 60 // 秒。受け取ったトークン（10 分）より短くする
)

// Exchanger は、交換を頼めるクライアント（OAUTH_EXCHANGE_CLIENTS）。秘密は SHA-256 だけを持つ
type Exchanger struct {
	ID         string
	SecretHash [32]byte
	Resources  []string // 替えてよい元のトークンの宛先（このクライアント自身の URL）
}

// ClientAuthError は、クライアントの身元が確かめられない時（RFC 6749 5.2 の invalid_client。HTTP は 401）
type ClientAuthError struct{ Description string }

func (e *ClientAuthError) Error() string { return "invalid_client: " + e.Description }

func (s *Service) exchanger(id, secret string) (Exchanger, error) {
	i := slices.IndexFunc(s.Exchangers, func(e Exchanger) bool { return e.ID == id })
	if i < 0 {
		if secret == "" {
			// DCR・CIMD の公開クライアント。身元を証明できないので、他人のトークンを替えさせない
			return Exchanger{}, tokenErr("unauthorized_client", "トークンの交換は、事前に登録したクライアントだけです")
		}
		return Exchanger{}, &ClientAuthError{"クライアントの ID か秘密が正しくありません"}
	}
	e := s.Exchangers[i]
	got := sha256.Sum256([]byte(secret))
	if secret == "" || subtle.ConstantTimeCompare(got[:], e.SecretHash[:]) != 1 {
		return Exchanger{}, &ClientAuthError{"クライアントの ID か秘密が正しくありません"}
	}
	return e, nil
}

func (s *Service) exchange(r TokenRequest) (Tokens, error) {
	if len(s.Exchangers) == 0 || s.Verifier == nil {
		return Tokens{}, tokenErr("unsupported_grant_type", "トークンの交換は設定されていません")
	}
	e, err := s.exchanger(r.ClientID, r.ClientSecret)
	if err != nil {
		return Tokens{}, err
	}
	if r.SubjectToken == "" || r.SubjectTokenType != TokenTypeAccessToken {
		return Tokens{}, tokenErr("invalid_request", "subject_token と subject_token_type="+TokenTypeAccessToken+" が要ります")
	}
	sub, err := s.Verifier.Verify(r.SubjectToken)
	if err != nil {
		return Tokens{}, tokenErr("invalid_grant", "subject_token が正しくありません: "+err.Error())
	}
	if sub.Actor != "" {
		// 交換したトークン（aud=/v2）をもう一度替えて、別の宛先へ広げさせない
		return Tokens{}, tokenErr("invalid_grant", "交換したトークンは、もう一度は替えられません")
	}
	if !slices.Contains(e.Resources, sub.Audience) {
		// 拾った他人宛てのトークンを、自分の秘密で替えさせない
		return Tokens{}, tokenErr("invalid_grant", "このクライアント宛てのトークンではありません（aud: "+sub.Audience+"）")
	}
	target := canonical(r.Resource)
	if target == "" {
		target = canonical(r.Audience)
	}
	if target != s.V2Audience {
		return Tokens{}, tokenErr("invalid_target", "交換で出せる宛先は "+s.V2Audience+" だけです")
	}
	have := strings.Fields(sub.Scope)
	scopes := have
	if r.Scope != "" {
		want, ok := parseScopes(r.Scope)
		if !ok || slices.ContainsFunc(want, func(x string) bool { return !slices.Contains(have, x) }) {
			return Tokens{}, tokenErr("invalid_scope", "元のトークンの範囲（"+sub.Scope+"）より広げられません")
		}
		scopes = want
	}
	now := s.Clock.Now()
	scope := strings.Join(scopes, " ")
	at, err := s.Signer.Sign(Claims{Issuer: s.Issuer, Subject: sub.Subject, Audience: s.V2Audience, Scope: scope, ClientID: sub.ClientID,
		Actor: e.ID, ID: uuid.Must(uuid.NewV7()).String(), IssuedAt: now, ExpiresAt: now.Add(ExchangeTTL * time.Second)})
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{Access: at, Scope: scope, ExpiresIn: ExchangeTTL, IssuedTokenType: TokenTypeAccessToken}, nil
}

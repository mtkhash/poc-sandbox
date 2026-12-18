package oauth

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"
)

// 偽物の確かめ（day68 ステップ3）。「jwt.<中身>」の中身を表から引く。表にないものは署名が違う扱い
type fakeVerifier map[string]Claims

func (v fakeVerifier) Verify(raw string) (Claims, error) {
	c, ok := v[raw]
	if !ok {
		return Claims{}, errors.New("署名が違います")
	}
	return c, nil
}

const (
	v2     = "http://localhost:8101/v2"
	secret = "0123456789abcdef0123456789abcdef-mcp"
)

func exchangeSetup() (*Service, *fakeSigner) {
	s, _, _, sg := setup()
	s.V2Audience = v2
	s.Exchangers = []Exchanger{{ID: "sns-mcp", SecretHash: sha256.Sum256([]byte(secret)), Resources: []string{resource}}}
	s.Verifier = fakeVerifier{
		"mcp-read":  {Subject: "u1", Audience: resource, Scope: "read", ClientID: "dcr_x"},
		"mcp-rw":    {Subject: "u1", Audience: resource, Scope: "read write", ClientID: "dcr_x"},
		"other-aud": {Subject: "u1", Audience: "http://127.0.0.1:9999", Scope: "read", ClientID: "dcr_x"},
		"exchanged": {Subject: "u1", Audience: v2, Scope: "read", ClientID: "dcr_x", Actor: "sns-mcp"},
	}
	return s, sg
}

func exReq(subject string) TokenRequest {
	return TokenRequest{GrantType: GrantTokenExchange, ClientID: "sns-mcp", ClientSecret: secret, SubjectToken: subject,
		SubjectTokenType: TokenTypeAccessToken, Resource: v2}
}

func TestExchange(t *testing.T) {
	s, sg := exchangeSetup()
	tk, err := s.Token(t.Context(), exReq("mcp-read"))
	if err != nil {
		t.Fatal(err)
	}
	c := sg.last
	if c.Audience != v2 || c.Actor != "sns-mcp" || c.Subject != "u1" || c.Scope != "read" || c.ClientID != "dcr_x" {
		t.Fatalf("claims: %+v", c)
	}
	if c.ExpiresAt.Sub(c.IssuedAt) != 5*time.Minute || tk.Refresh != "" || tk.IssuedTokenType != TokenTypeAccessToken {
		t.Fatalf("tokens: %+v", tk)
	}
	// 狭めるのはよい
	r := exReq("mcp-rw")
	r.Scope = "read"
	if _, err := s.Token(t.Context(), r); err != nil || sg.last.Scope != "read" {
		t.Fatalf("narrow: %v %q", err, sg.last.Scope)
	}
}

func TestExchangeRefused(t *testing.T) {
	s, _ := exchangeSetup()
	cases := []struct {
		name string
		edit func(*TokenRequest)
		want string
	}{
		{"公開クライアント（秘密なし）", func(r *TokenRequest) { r.ClientID, r.ClientSecret = "dcr_x", "" }, "unauthorized_client"},
		{"秘密が違う", func(r *TokenRequest) { r.ClientSecret = strings.Repeat("x", 36) }, "invalid_client"},
		{"秘密なし（登録済みの ID）", func(r *TokenRequest) { r.ClientSecret = "" }, "invalid_client"},
		{"署名が違う", func(r *TokenRequest) { r.SubjectToken = "forged" }, "invalid_grant"},
		{"ほかの宛先のトークン", func(r *TokenRequest) { r.SubjectToken = "other-aud" }, "invalid_grant"},
		{"交換したものをもう一度", func(r *TokenRequest) { r.SubjectToken = "exchanged" }, "invalid_grant"},
		{"宛先が /v2 でない", func(r *TokenRequest) { r.Resource = "http://evil.example" }, "invalid_target"},
		{"範囲を広げる", func(r *TokenRequest) { r.Scope = "read write" }, "invalid_scope"},
		{"subject_token_type なし", func(r *TokenRequest) { r.SubjectTokenType = "" }, "invalid_request"},
	}
	for _, c := range cases {
		r := exReq("mcp-read")
		c.edit(&r)
		_, err := s.Token(t.Context(), r)
		var te *TokenError
		var ce *ClientAuthError
		got := ""
		switch {
		case errors.As(err, &te):
			got = te.Code
		case errors.As(err, &ce):
			got = "invalid_client"
		}
		if got != c.want {
			t.Errorf("%s: got %q (%v), want %s", c.name, got, err, c.want)
		}
	}
}

// Package oauthjwt は、OAuth のアクセストークンを ES256 で署名し、公開鍵を JWKS で出す（day68 ステップ2）。
// BFF ↔ Go の JWT（HS256、JWT_SECRET）とは別の鍵にする。共有の秘密を MCP サーバーに渡すと、確かめるだけでなく作れてしまうので、
// MCP サーバーには公開鍵だけを渡す（day29 で Google の ID トークンを Google の JWKS で確かめたのと同じ形）
package oauthjwt

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"

	"sns-api/internal/account/internal/core/oauth"

	"github.com/golang-jwt/jwt/v5"
)

type Signer struct {
	key *ecdsa.PrivateKey
	kid string
}

// ParseKey は、P-256 の秘密鍵を読む。PEM（-----BEGIN …）か、DER の base64（compose の 1 行に書くため）
func ParseKey(s string) (*Signer, error) {
	var der []byte
	if strings.HasPrefix(strings.TrimSpace(s), "-----BEGIN") {
		b, _ := pem.Decode([]byte(s))
		if b == nil {
			return nil, errors.New("PEM が読めません")
		}
		der = b.Bytes
	} else {
		var err error
		if der, err = base64.StdEncoding.DecodeString(strings.TrimSpace(s)); err != nil {
			return nil, errors.New("PEM か DER の base64 にしてください")
		}
	}
	var key *ecdsa.PrivateKey
	if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		ek, ok := k.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("EC（P-256）の鍵にしてください")
		}
		key = ek
	} else if ek, err := x509.ParseECPrivateKey(der); err == nil {
		key = ek
	} else {
		return nil, errors.New("鍵が読めません（PKCS#8 か SEC 1）")
	}
	if key.Curve != elliptic.P256() {
		return nil, errors.New("P-256 の鍵にしてください（ES256）")
	}
	s2 := &Signer{key: key}
	s2.kid = thumbprint(s2.jwk())
	return s2, nil
}

type claims struct {
	Scope    string `json:"scope"`
	ClientID string `json:"client_id"`
	Act      *actor `json:"act,omitempty"` // 交換したトークンだけ（RFC 8693 4.1。day68 ステップ3）
	jwt.RegisteredClaims
}

type actor struct {
	Sub string `json:"sub"`
}

func (s *Signer) Sign(c oauth.Claims) (string, error) {
	var act *actor
	if c.Actor != "" {
		act = &actor{Sub: c.Actor}
	}
	t := jwt.NewWithClaims(jwt.SigningMethodES256, claims{Scope: c.Scope, ClientID: c.ClientID, Act: act, RegisteredClaims: jwt.RegisteredClaims{
		Issuer: c.Issuer, Subject: c.Subject, Audience: jwt.ClaimStrings{c.Audience}, ID: c.ID,
		IssuedAt: jwt.NewNumericDate(c.IssuedAt), ExpiresAt: jwt.NewNumericDate(c.ExpiresAt),
	}})
	t.Header["kid"] = s.kid
	t.Header["typ"] = "at+jwt" // RFC 9068。ID トークンなど、ほかの JWT と取り違えさせない
	return t.SignedString(s.key)
}

// Verify は、自分が出したアクセストークンを確かめる（day68 ステップ3）。署名（ES256・この鍵）・typ・iss・exp を見て、宛先（aud）は返すだけ。
// 宛先で断るのは呼ぶ側（交換は Exchanger の Resources、/v2 は V2Audience）。宛先ごとに受けてよいものが違うため
func (s *Signer) Verify(raw string, issuer string) (oauth.Claims, error) {
	var c claims
	t, err := jwt.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		if kid, _ := t.Header["kid"].(string); kid != s.kid {
			return nil, errors.New("知らない鍵（kid）です")
		}
		return &s.key.PublicKey, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired())
	if err != nil {
		return oauth.Claims{}, err
	}
	if typ, _ := t.Header["typ"].(string); typ != "at+jwt" {
		return oauth.Claims{}, errors.New("アクセストークン（typ: at+jwt）ではありません")
	}
	if len(c.Audience) != 1 {
		return oauth.Claims{}, errors.New("aud は 1 つだけにしてください")
	}
	out := oauth.Claims{Issuer: c.Issuer, Subject: c.Subject, Audience: c.Audience[0], Scope: c.Scope, ClientID: c.ClientID, ID: c.ID,
		IssuedAt: c.IssuedAt.Time, ExpiresAt: c.ExpiresAt.Time}
	if c.Act != nil {
		out.Actor = c.Act.Sub
	}
	return out, nil
}

// IsAccessToken は、JWT の header が at+jwt か（/v2 の入口で、API キー・BFF の JWT と見分ける。署名はまだ見ない）
func IsAccessToken(raw string) bool {
	h, _, ok := strings.Cut(raw, ".")
	if !ok {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(h)
	if err != nil {
		return false
	}
	var v struct {
		Typ string `json:"typ"`
	}
	return json.Unmarshal(b, &v) == nil && v.Typ == "at+jwt"
}

// Bound は、issuer を固定した確かめ（oauth.Verifier を満たす）
type Bound struct {
	*Signer
	Issuer string
}

func (b Bound) Verify(raw string) (oauth.Claims, error) { return b.Signer.Verify(raw, b.Issuer) }

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (s *Signer) jwk() map[string]string {
	pub := s.key.PublicKey
	x, y := make([]byte, 32), make([]byte, 32)
	pub.X.FillBytes(x)
	pub.Y.FillBytes(y)
	return map[string]string{"kty": "EC", "crv": "P-256", "x": b64(x), "y": b64(y)}
}

// thumbprint は、RFC 7638 の JWK の指紋（必須の項目だけを辞書順に並べた JSON の SHA-256）
func thumbprint(j map[string]string) string {
	b := []byte(`{"crv":"` + j["crv"] + `","kty":"` + j["kty"] + `","x":"` + j["x"] + `","y":"` + j["y"] + `"}`)
	h := sha256.Sum256(b)
	return b64(h[:])
}

// JWKS は、公開鍵の一覧の JSON。鍵を入れ替える時は、古い鍵もしばらく並べる（今は 1 つ）
func (s *Signer) JWKS() []byte {
	j := s.jwk()
	j["kid"], j["use"], j["alg"] = s.kid, "sig", "ES256"
	b, _ := json.Marshal(map[string]any{"keys": []map[string]string{j}})
	return b
}

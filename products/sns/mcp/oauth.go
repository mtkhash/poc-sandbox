package main

// MCP サーバーを OAuth のリソースサーバーにする（day68 ステップ3）。
//
//	入口: Bearer のトークンを SNS の公開鍵（JWKS）で確かめる。iss が SNS、aud が自分（-resource）、typ が at+jwt、期限内
//	      なければ 401 と WWW-Authenticate: resource_metadata（PRM の URL）。クライアントはそこから AS を見つける
//	出口: 受け取ったトークンは /v2 に渡さない（MCP の仕様の token passthrough の禁止）。
//	      AS で交換（RFC 8693）して aud=/v2 のトークンを受け取り、期限の少し前まで覚える

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"
)

// asMeta は、AS のメタデータ（RFC 8414）の要る所
type asMeta struct {
	Issuer        string `json:"issuer"`
	JWKSURI       string `json:"jwks_uri"`
	TokenEndpoint string `json:"token_endpoint"`
}

func fetchJSON(ctx context.Context, c *http.Client, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: 状態 %d", u, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(v)
}

func discoverAS(ctx context.Context, c *http.Client, issuer string) (asMeta, error) {
	var m asMeta
	if err := fetchJSON(ctx, c, issuer+"/.well-known/oauth-authorization-server", &m); err != nil {
		return asMeta{}, err
	}
	if m.Issuer != issuer { // 中の issuer が組み立てた URL と違えば使わない（MCP の仕様）
		return asMeta{}, fmt.Errorf("AS のメタデータの issuer が違います: %s", m.Issuer)
	}
	return m, nil
}

// jwks は、AS の公開鍵の覚え。知らない kid が来た時だけ取り直す（鍵の入れ替えに付いていく）。取り直しは 30 秒に 1 回まで
type jwks struct {
	url  string
	http *http.Client
	mu   sync.Mutex
	keys map[string]*ecdsa.PublicKey
	last time.Time
}

func (j *jwks) key(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if k, ok := j.keys[kid]; ok {
		return k, nil
	}
	if time.Since(j.last) < 30*time.Second {
		return nil, fmt.Errorf("知らない鍵（kid）です: %s", kid)
	}
	j.last = time.Now()
	var set struct {
		Keys []struct{ Kty, Crv, X, Y, Kid string }
	}
	if err := fetchJSON(ctx, j.http, j.url, &set); err != nil {
		return nil, err
	}
	j.keys = map[string]*ecdsa.PublicKey{}
	for _, k := range set.Keys {
		x, err1 := base64.RawURLEncoding.DecodeString(k.X)
		y, err2 := base64.RawURLEncoding.DecodeString(k.Y)
		if k.Kty != "EC" || k.Crv != "P-256" || err1 != nil || err2 != nil {
			continue
		}
		j.keys[k.Kid] = &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
	}
	if k, ok := j.keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("知らない鍵（kid）です: %s", kid)
}

type atClaims struct {
	Scope    string `json:"scope"`
	ClientID string `json:"client_id"`
	jwt.RegisteredClaims
}

// verifier は、go-sdk の auth.RequireBearerToken に渡す確かめ。失敗は auth.ErrInvalidToken（401）
func verifier(issuer, resource string, keys *jwks) auth.TokenVerifier {
	return func(ctx context.Context, raw string, _ *http.Request) (*auth.TokenInfo, error) {
		var c atClaims
		t, err := jwt.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
			kid, _ := t.Header["kid"].(string)
			return keys.key(ctx, kid)
		}, jwt.WithValidMethods([]string{"ES256"}), jwt.WithIssuer(issuer), jwt.WithAudience(resource), jwt.WithExpirationRequired())
		if err != nil {
			return nil, fmt.Errorf("%w: %v", auth.ErrInvalidToken, err)
		}
		if typ, _ := t.Header["typ"].(string); typ != "at+jwt" {
			return nil, fmt.Errorf("%w: アクセストークン（typ: at+jwt）ではありません", auth.ErrInvalidToken)
		}
		return &auth.TokenInfo{Scopes: strings.Fields(c.Scope), Expiration: c.ExpiresAt.Time, UserID: c.Subject,
			Extra: map[string]any{"raw": raw, "jti": c.ID, "client_id": c.ClientID}}, nil
	}
}

// requireScopeForTools は、書く道具（tools/call の name）を呼ぶ時だけ write を求める（道具ごとの範囲）。
// SDK の RequireBearerToken は、すべての要求に同じ範囲を求める作りで、道具ごとには分けられないので自前で見る。
// 足りなければ 403 と insufficient_scope（要る範囲を全部。MCP の仕様）。クライアントは同意をやり直して範囲を広げられる
func requireScopeForTools(need map[string]string, prmURL string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ti := auth.TokenInfoFromContext(r.Context())
		if ti == nil || r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var m struct {
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if json.Unmarshal(body, &m) == nil && m.Method == "tools/call" {
			if s, ok := need[m.Params.Name]; ok && !slices.Contains(ti.Scopes, s) {
				want := strings.Join(append(slices.Clone(ti.Scopes), s), " ")
				w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer error="insufficient_scope", scope=%q, resource_metadata=%q, error_description=%q`,
					want, prmURL, m.Params.Name+" には "+s+" の範囲が要ります"))
				http.Error(w, "insufficient scope", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// exchanger は、受け取ったトークンを /v2 宛てに替える（RFC 8693）。替えたものは、元のトークン（jti）ごとに期限の 30 秒前まで覚える
type exchanger struct {
	endpoint, audience, clientID, secret string
	http                                 *http.Client
	cache                                bool // -lab-no-exchange-cache で false（計測用）
	mu                                   sync.Mutex
	got                                  map[string]exchanged
}

type exchanged struct {
	token string
	until time.Time
}

// exchangeError は、AS が交換を断った時（モデルに読ませる文にする）
type exchangeError struct{ code, desc string }

func (e *exchangeError) Error() string {
	return "トークンを /v2 宛てに替えられません: " + e.code + " " + e.desc
}

func (x *exchanger) token(ctx context.Context) (string, error) {
	ti := auth.TokenInfoFromContext(ctx)
	if ti == nil {
		return "", errors.New("トークンがありません")
	}
	raw, _ := ti.Extra["raw"].(string)
	jti, _ := ti.Extra["jti"].(string)
	if x.cache {
		x.mu.Lock()
		e, ok := x.got[jti]
		x.mu.Unlock()
		if ok && time.Now().Before(e.until) {
			return e.token, nil
		}
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token": {raw},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "resource": {x.audience}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(x.clientID), url.QueryEscape(x.secret))
	resp, err := x.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("AS に届きません: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken      string `json:"access_token"`
		ExpiresIn        int    `json:"expires_in"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", &exchangeError{out.Error, out.ErrorDescription}
	}
	if x.cache {
		x.mu.Lock()
		now := time.Now()
		for k, e := range x.got { // 期限の過ぎたものを捨てる
			if now.After(e.until) {
				delete(x.got, k)
			}
		}
		x.got[jti] = exchanged{out.AccessToken, now.Add(time.Duration(out.ExpiresIn)*time.Second - 30*time.Second)}
		x.mu.Unlock()
	}
	return out.AccessToken, nil
}

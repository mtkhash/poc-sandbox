package google

import (
	"sns-api/internal/account/internal/core/identity"

	"context"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ---- Google の ID トークンを確かめる（day29） ----
//
// day23・day25 の JWT は、自分で HS256 の鍵で署名し、自分で確かめた（鍵は1つで、確かめる側も作れる）。
// ここでは Google が秘密鍵で署名したものを、公開鍵（JWKS）で確かめる側になる（RS256。確かめられるが、作れない）。
// BFF が Google から受け取ったトークンでも、BFF を信じず、ここで署名と中身を全部確かめる

// 確かめられなかった理由は、core が見分けられる形（identity.ErrInvalid・identity.ErrUnavailable）に包む
var (
	errIDTokenInvalid = fmt.Errorf("ID トークンが正しくありません: %w", identity.ErrInvalid)
	errIdPUnavailable = fmt.Errorf("IdP を使えません: %w", identity.ErrUnavailable)
)

// Verifier は1つの IdP（Google）の確かめ役。公開鍵は取りに行った時の Cache-Control の間だけ覚えておく
type Verifier struct {
	issuer   string   // ディスカバリーの issuer。iss はこれと一致しなければならない
	issuers  []string // iss として受ける値（Google は https なしの accounts.google.com も出す）
	clientID string   // aud。この SNS が Google に登録したクライアント ID
	client   *http.Client
	now      func() time.Time

	mu        sync.Mutex
	jwksURI   string
	keys      map[string]*rsa.PublicKey // kid → 公開鍵
	expires   time.Time                 // 鍵の覚えておく期限（Cache-Control の max-age）
	lastFetch time.Time
}

// refetchMinInterval は、知らない kid が来た時に取り直す間隔の下限。でたらめな kid を送り続けられても、Google に毎回取りに行かない
const refetchMinInterval = time.Minute

func New(issuer, clientID string, client *http.Client) *Verifier {
	issuers := []string{issuer}
	if issuer == "https://accounts.google.com" {
		issuers = append(issuers, "accounts.google.com")
	}
	return &Verifier{issuer: issuer, issuers: issuers, clientID: clientID, client: client, now: time.Now}
}

// googleClaims は、ID トークンの中身のうち使うもの
type googleClaims struct {
	Nonce         string `json:"nonce"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	jwt.RegisteredClaims
}

// Verify は、identity.IdP を満たす。ID トークンを確かめて、使う値だけを返す
func (v *Verifier) Verify(ctx context.Context, idToken, nonce string) (identity.Claims, error) {
	c, err := v.verify(ctx, idToken, nonce)
	if err != nil {
		return identity.Claims{}, err
	}
	return identity.Claims{Subject: c.Subject, Email: c.Email, EmailVerified: c.EmailVerified, Expires: c.ExpiresAt.Time}, nil
}

// verify は、署名（RS256・JWKS の公開鍵）、iss、aud、exp、nonce を確かめる
func (v *Verifier) verify(ctx context.Context, raw, nonce string) (googleClaims, error) {
	var c googleClaims
	var keyErr error
	_, err := jwt.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		k, err := v.key(ctx, kid)
		keyErr = err
		return k, err
	},
		// alg はトークンの頭に書いてあるが、それを信じない。RS256 だけを受ける（none や、公開鍵を HS256 の鍵にする攻撃を止める）
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithAudience(v.clientID),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(30*time.Second), // 時計のずれ
		jwt.WithTimeFunc(v.now),
	)
	if errors.Is(keyErr, errIdPUnavailable) {
		return googleClaims{}, keyErr
	}
	if err != nil {
		return googleClaims{}, fmt.Errorf("%w: %w", errIDTokenInvalid, err)
	}
	if !slices.Contains(v.issuers, c.Issuer) {
		return googleClaims{}, fmt.Errorf("%w: iss が %q", errIDTokenInvalid, c.Issuer)
	}
	// nonce は、このログインのために BFF が作った値。他の時に発行された ID トークンを差し込まれても、ここで断る
	if c.Nonce == "" || subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(nonce)) != 1 {
		return googleClaims{}, fmt.Errorf("%w: nonce が違います", errIDTokenInvalid)
	}
	if c.Subject == "" {
		return googleClaims{}, fmt.Errorf("%w: sub がありません", errIDTokenInvalid)
	}
	return c, nil
}

// ---- Back-Channel Logout の logout token（day60 ステップ5。OpenID Back-Channel Logout 1.0 の 2.4・2.6） ----

// backchannelEvent は、logout token の events に入る印
const backchannelEvent = "http://schemas.openid.net/event/backchannel-logout"

// logoutMaxAge は、iat からどれだけの間 logout token を受けるか。exp は任意なので、iat で区切る（jti もこの間だけ覚えればよい）
const logoutMaxAge = 10 * time.Minute

type logoutClaims struct {
	Nonce  *json.RawMessage           `json:"nonce"` // あってはならない（ID トークンを logout token として送り込まれるのを止める）
	Events map[string]json.RawMessage `json:"events"`
	Sid    string                     `json:"sid"`
	jwt.RegisteredClaims
}

// VerifyLogout は、identity.IdP を満たす。ID トークンと同じ鍵（JWKS）で署名されるので、中身で ID トークンと見分ける:
// events にその印があり、nonce がない。ほかに iss・aud・iat（新しすぎず古すぎない）・exp（あれば）・jti・sub か sid
func (v *Verifier) VerifyLogout(ctx context.Context, raw string) (identity.LogoutClaims, error) {
	var c logoutClaims
	var keyErr error
	_, err := jwt.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		k, err := v.key(ctx, kid)
		keyErr = err
		return k, err
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithAudience(v.clientID),
		jwt.WithIssuedAt(), // exp は任意（あれば確かめる）
		jwt.WithLeeway(30*time.Second),
		jwt.WithTimeFunc(v.now),
	)
	if errors.Is(keyErr, errIdPUnavailable) {
		return identity.LogoutClaims{}, keyErr
	}
	bad := func(why string) (identity.LogoutClaims, error) {
		return identity.LogoutClaims{}, fmt.Errorf("%w: logout token の%s", errIDTokenInvalid, why)
	}
	switch {
	case err != nil:
		return identity.LogoutClaims{}, fmt.Errorf("%w: %w", errIDTokenInvalid, err)
	case !slices.Contains(v.issuers, c.Issuer):
		return bad("iss が " + strconv.Quote(c.Issuer))
	case c.IssuedAt == nil:
		return bad("iat がありません")
	case v.now().Sub(c.IssuedAt.Time) > logoutMaxAge+30*time.Second:
		return bad("iat が古すぎます")
	case c.ID == "":
		return bad("jti がありません")
	case c.Nonce != nil:
		return bad("中に nonce があります（ID トークンではないか）")
	case c.Subject == "" && c.Sid == "":
		return bad("sub も sid もありません")
	}
	ev, ok := c.Events[backchannelEvent]
	if !ok || !strings.HasPrefix(strings.TrimSpace(string(ev)), "{") {
		return bad("events に " + backchannelEvent + " の印がありません")
	}
	return identity.LogoutClaims{Issuer: c.Issuer, Subject: c.Subject, SessionID: c.Sid, JTI: c.ID,
		Expires: c.IssuedAt.Time.Add(logoutMaxAge + time.Minute)}, nil
}

// key は kid の公開鍵を返す。覚えている鍵が期限切れか、知らない kid なら取り直す（鍵の入れ替えの後に来たトークン）
func (v *Verifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now()
	if k, ok := v.keys[kid]; ok && now.Before(v.expires) {
		return k, nil
	}
	_, known := v.keys[kid]
	if v.keys == nil || now.After(v.expires) || (!known && now.Sub(v.lastFetch) >= refetchMinInterval) {
		if err := v.fetch(ctx); err != nil {
			if k, ok := v.keys[kid]; ok {
				return k, nil // 取りに行けなくても、知っている鍵なら使い続ける（Google が一時的に落ちてもログインを止めない）
			}
			return nil, fmt.Errorf("%w: %w", errIdPUnavailable, err)
		}
	}
	if k, ok := v.keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("知らない kid です: %q", kid)
}

// fetch は、ディスカバリー（/.well-known/openid-configuration）で jwks_uri を知り、公開鍵を取る
func (v *Verifier) fetch(ctx context.Context) error {
	v.lastFetch = v.now()
	if v.jwksURI == "" {
		var d struct {
			Issuer  string `json:"issuer"`
			JWKSURI string `json:"jwks_uri"`
		}
		if _, err := v.getJSON(ctx, strings.TrimSuffix(v.issuer, "/")+"/.well-known/openid-configuration", &d); err != nil {
			return err
		}
		if d.Issuer != v.issuer {
			return fmt.Errorf("ディスカバリーの issuer が %q", d.Issuer)
		}
		v.jwksURI = d.JWKSURI
	}
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	maxAge, err := v.getJSON(ctx, v.jwksURI, &set)
	if err != nil {
		return err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return errors.New("JWKS に使える鍵がありません")
	}
	v.keys = keys
	v.expires = v.now().Add(maxAge)
	return nil
}

// getJSON は GET して JSON を読み、Cache-Control の max-age を返す（なければ1時間）
func (v *Verifier) getJSON(ctx context.Context, url string, out any) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	res, err := v.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("%s: %s", url, res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return 0, err
	}
	maxAge := time.Hour
	for _, d := range strings.Split(res.Header.Get("Cache-Control"), ",") {
		if s, ok := strings.CutPrefix(strings.TrimSpace(d), "max-age="); ok {
			if n, err := strconv.Atoi(s); err == nil {
				maxAge = time.Duration(n) * time.Second
			}
		}
	}
	return maxAge, nil
}

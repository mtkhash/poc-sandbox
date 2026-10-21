package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// 偽の IdP（day29 ステップ4）。自分の RSA の鍵で ID トークンに署名し、ディスカバリーと JWKS を出す。
// Google の本物の鍵では署名できないので、確かめる側（oidcVerifier）の振る舞いは、この偽物で1つずつ崩して試す

const testClientID = "sns-test.apps.googleusercontent.com"

type fakeIdP struct {
	srv     *httptest.Server
	keys    map[string]*rsa.PrivateKey // kid → 秘密鍵。JWKS にはこの公開鍵を出す
	fetches atomic.Int32               // JWKS を取りに来た回数
	down    atomic.Bool                // true の間は JWKS が 503
}

func newFakeIdP(t *testing.T, kids ...string) *fakeIdP {
	t.Helper()
	f := &fakeIdP{keys: map[string]*rsa.PrivateKey{}}
	for _, kid := range kids {
		f.addKey(t, kid)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": f.srv.URL, "jwks_uri": f.srv.URL + "/certs"})
	})
	mux.HandleFunc("/certs", func(w http.ResponseWriter, _ *http.Request) {
		f.fetches.Add(1)
		if f.down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		var ks []map[string]string
		for kid, k := range f.keys {
			ks = append(ks, map[string]string{
				"kty": "RSA", "use": "sig", "alg": "RS256", "kid": kid,
				"n": base64.RawURLEncoding.EncodeToString(k.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
			})
		}
		w.Header().Set("Cache-Control", "public, max-age=3600") // Google は約 6.7時間（ステップ1）
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": ks})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIdP) addKey(t *testing.T, kid string) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f.keys[kid] = k
}

// claims は、正しい ID トークンの中身。テストごとに1つ崩す
func (f *fakeIdP) claims(nonce string) googleClaims {
	now := time.Now()
	return googleClaims{
		Nonce: nonce, Email: "alice@example.com", EmailVerified: true, Name: "Alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: f.srv.URL, Subject: "1234567890", Audience: jwt.ClaimStrings{testClientID},
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
}

func (f *fakeIdP) sign(t *testing.T, kid string, c googleClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(f.keys[kid])
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const testNonce = "nonce-0123456789abcdef"

func TestVerifyIDToken(t *testing.T) {
	idp := newFakeIdP(t, "k1")
	other := newFakeIdP(t, "k1") // 同じ kid を名乗る、別の鍵の IdP（攻撃者が自分で立てたもの）
	v := newOIDCVerifier(idp.srv.URL, testClientID, idp.srv.Client())
	ctx := context.Background()

	pub := &idp.keys["k1"].PublicKey
	hsWithPublicKey := func() string {
		// 公開鍵（誰でも取れる）を HS256 の共通の鍵として署名する。alg を頭の値どおりに信じる実装だと通る
		c := idp.claims(testNonce)
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
		tok.Header["kid"] = "k1"
		s, _ := tok.SignedString(pub.N.Bytes())
		return s
	}
	none := func() string {
		tok := jwt.NewWithClaims(jwt.SigningMethodNone, idp.claims(testNonce))
		tok.Header["kid"] = "k1"
		s, _ := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
		return s
	}
	with := func(edit func(*googleClaims)) string {
		c := idp.claims(testNonce)
		edit(&c)
		return idp.sign(t, "k1", c)
	}
	tampered := func() string {
		// 署名の後に、中身の sub だけを書き換える（署名はそのまま）
		s := idp.sign(t, "k1", idp.claims(testNonce))
		parts := strings.Split(s, ".")
		c := idp.claims(testNonce)
		c.Subject = "999-admin"
		b, _ := json.Marshal(c)
		parts[1] = base64.RawURLEncoding.EncodeToString(b)
		return parts[0] + "." + parts[1] + "." + parts[2]
	}

	cases := []struct {
		name  string
		token string
		nonce string
		ok    bool
	}{
		{"正しいもの", idp.sign(t, "k1", idp.claims(testNonce)), testNonce, true},
		{"alg: none", none(), testNonce, false},
		{"公開鍵を HS256 の鍵にした", hsWithPublicKey(), testNonce, false},
		{"中身を書き換えた", tampered(), testNonce, false},
		{"別の IdP の鍵で署名（kid は同じ）", other.sign(t, "k1", idp.claims(testNonce)), testNonce, false},
		{"aud が別のサイト", with(func(c *googleClaims) { c.Audience = jwt.ClaimStrings{"evil.apps.googleusercontent.com"} }), testNonce, false},
		{"iss が別", with(func(c *googleClaims) { c.Issuer = "https://evil.example" }), testNonce, false},
		{"期限切れ（1分前）", with(func(c *googleClaims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute)) }), testNonce, false},
		{"期限切れ（10秒前。ずれの30秒の内）", with(func(c *googleClaims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-10 * time.Second)) }), testNonce, true},
		{"exp がない", with(func(c *googleClaims) { c.ExpiresAt = nil }), testNonce, false},
		{"nonce が違う（別のログインの ID トークン）", idp.sign(t, "k1", idp.claims("nonce-of-another-login")), testNonce, false},
		{"nonce がない", with(func(c *googleClaims) { c.Nonce = "" }), "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := v.verify(ctx, tc.token, tc.nonce)
			if tc.ok && err != nil {
				t.Fatalf("通るはずが: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("断るはずが通った")
			}
			if err != nil {
				t.Log(err)
			}
		})
	}
	t.Logf("JWKS を取りに来た回数: %d", idp.fetches.Load())
}

// 鍵の入れ替え。IdP が新しい鍵（k2）で署名し始めても、ログインが止まらないこと。
// でたらめな kid を送り続けられても、IdP に取りに行く回数が増えないこと
func TestKeyRotation(t *testing.T) {
	idp := newFakeIdP(t, "k1")
	now := time.Now()
	v := newOIDCVerifier(idp.srv.URL, testClientID, idp.srv.Client())
	v.now = func() time.Time { return now }
	ctx := context.Background()
	verify := func(kid string) error {
		c := idp.claims(testNonce)
		c.IssuedAt, c.ExpiresAt = jwt.NewNumericDate(now), jwt.NewNumericDate(now.Add(time.Hour))
		_, err := v.verify(ctx, idp.sign(t, kid, c), testNonce)
		return err
	}
	step := func(name string, err error, wantOK bool, wantFetches int32) {
		t.Helper()
		if (err == nil) != wantOK {
			t.Fatalf("%s: err=%v", name, err)
		}
		if got := idp.fetches.Load(); got != wantFetches {
			t.Fatalf("%s: 取りに来た回数 %d（期待 %d）", name, got, wantFetches)
		}
		t.Logf("%-40s ok=%-5v 取りに来た回数=%d %v", name, err == nil, idp.fetches.Load(), errOrEmpty(err))
	}

	step("1回目（鍵を取りに行く）", verify("k1"), true, 1)
	step("2回目（覚えた鍵で）", verify("k1"), true, 1)

	idp.addKey(t, "k2") // IdP が新しい鍵を足し、それで署名し始めた
	now = now.Add(5 * time.Minute)
	step("知らない kid（k2）→ 1回だけ取り直す", verify("k2"), true, 2)

	forged := func(kid string) error {
		_, err := v.verify(ctx, mustSignWithKid(t, idp, "k1", kid, now), testNonce)
		return err
	}
	now = now.Add(5 * time.Minute)
	step("でたらめな kid（1回目）→ 取り直すが、ない", forged("random-1"), false, 3)
	for i := range 100 {
		_ = forged("random-x" + string(rune('a'+i%26)))
	}
	step("でたらめな kid を100回 → 1分の間は取りに行かない", forged("random-2"), false, 3)

	now = now.Add(2 * time.Hour) // 覚えておく期限（max-age 3600秒）を過ぎた
	idp.down.Store(true)
	step("期限切れ・IdP が落ちている・知っている kid → 古い鍵で通す", verify("k1"), true, 4)
	now = now.Add(2 * time.Minute)
	err := forged("k3")
	step("IdP が落ちている・知らない kid → 503", err, false, 5)
	if !errors.Is(err, errIdPUnavailable) {
		t.Fatalf("503 の扱い（errIdPUnavailable）のはずが: %v", err)
	}
}

// mustSignWithKid は、k1 の鍵で署名し、頭の kid だけを別の値にする（JWKS にない kid のトークン）
func mustSignWithKid(t *testing.T, idp *fakeIdP, keyKid, headerKid string, now time.Time) string {
	t.Helper()
	c := idp.claims(testNonce)
	c.IssuedAt, c.ExpiresAt = jwt.NewNumericDate(now), jwt.NewNumericDate(now.Add(time.Hour))
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tok.Header["kid"] = headerKid
	s, err := tok.SignedString(idp.keys[keyKid])
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func errOrEmpty(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

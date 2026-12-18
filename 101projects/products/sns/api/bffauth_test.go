package main

// BFF の証明（day76 ステップ5）。トークンの形の決まりと、除外した道、mTLS の名前の確かめ
import (
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var testBFFKey = []byte("test-service-key")

func signBFF(t testing.TB, key []byte, sub, aud string, iat time.Time, life time.Duration) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: sub, Audience: jwt.ClaimStrings{aud}, IssuedAt: jwt.NewNumericDate(iat), ExpiresAt: jwt.NewNumericDate(iat.Add(life)),
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestServiceToken(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name string
		tok  string
		ok   bool
	}{
		{"正しい", signBFF(t, testBFFKey, "sns-web", "sns-api", now, time.Minute), true},
		{"なし", "", false},
		{"期限切れ", signBFF(t, testBFFKey, "sns-web", "sns-api", now.Add(-2*time.Minute), time.Minute), false},
		{"aud 違い", signBFF(t, testBFFKey, "sns-web", "other", now, time.Minute), false},
		{"sub 違い", signBFF(t, testBFFKey, "sns-mcp", "sns-api", now, time.Minute), false},
		{"寿命が長い", signBFF(t, testBFFKey, "sns-web", "sns-api", now, time.Hour), false},
		{"別の鍵", signBFF(t, []byte("other"), "sns-web", "sns-api", now, time.Minute), false},
	}
	for _, c := range cases {
		if err := checkServiceToken(c.tok, testBFFKey, now); (err == nil) != c.ok {
			t.Errorf("%s: err=%v", c.name, err)
		}
	}
}

func TestRequireBFF(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	h := requireBFF("token", testBFFKey, ok)
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/timeline", 401},
		{"POST", "/backchannel-logout", 204}, // IdP が直に送る
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
	if requireBFF("", nil, ok) == nil {
		t.Fatal("空なら next をそのまま返す")
	}
}

func TestClientCertName(t *testing.T) {
	req := httptest.NewRequest("GET", "/timeline", nil)
	if checkClientCert(req) == nil {
		t.Error("平文を通した")
	}
	for name, want := range map[string]bool{"sns-web": true, "sns-mcp": false} {
		req.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{Subject: pkix.Name{CommonName: name}}}}}
		if err := checkClientCert(req); (err == nil) != want {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}

// BenchmarkServiceToken は、Go での検証1回の時間（day76 ステップ5 の D）
func BenchmarkServiceToken(b *testing.B) {
	tok := signBFF(b, testBFFKey, "sns-web", "sns-api", time.Now(), time.Minute)
	for b.Loop() {
		if err := checkServiceToken(tok, testBFFKey, time.Now()); err != nil {
			b.Fatal(err)
		}
	}
}

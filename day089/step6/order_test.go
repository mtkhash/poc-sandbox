// day89 ステップ6: 本物の newHandler（main.go）に本物の DB をつなぎ、正しいリクエストと守りの結果を1行の表で出す。
// 複製の package main に置いて流す（run.py）。順番を入れ替えるのは run.py
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sns-api/internal/account"
	"sns-api/internal/adapter/nextjs"
	"sns-api/oapi"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type orderQueries struct{ n atomic.Int64 }

func (c *orderQueries) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *orderQueries) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestOrder(t *testing.T) {
	ctx := context.Background()
	fatal := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	fatal(err)
	der, err := x509.MarshalPKCS8PrivateKey(k)
	fatal(err)
	t.Setenv("OAUTH_SIGNING_KEY", base64.StdEncoding.EncodeToString(der))
	t.Setenv("OAUTH_EXCHANGE_CLIENTS", "sns-mcp="+strings.Repeat("x", 32)+"@http://127.0.0.1:8104")
	t.Setenv("BFF_AUTH", "token")
	t.Setenv("SERVICE_TOKEN_KEY", string(testBFFKey))
	t.Setenv("PROXY_SECRET", "proxy")
	t.Setenv("V1_RATE_PER_SEC", "0.01") // 途中で戻らないように

	cfg, err := pgxpool.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	fatal(err)
	q := &orderQueries{}
	cfg.ConnConfig.Tracer = q
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	fatal(err)
	defer pool.Close()
	social, err := pgxpool.New(ctx, os.Getenv("TEST_DATABASE_URL"))
	fatal(err)
	defer social.Close()
	spec, err := oapi.GetSwagger()
	fatal(err)
	auth := authConfig{jwtSecret: []byte(strings.Repeat("s", 32)), accessTTL: time.Minute, refreshTTL: time.Hour}
	logins := newLoginLimiter("login", time.Hour, 3, time.Hour, 100, nil, "open") // IP ごとに 3 回
	t.Setenv("ERASE_EVERY", "1h")                                                 // 裏の仕事の問い合わせを、数える間に入れない
	f, err := newFeatures(deps{accountPool: pool, socialPool: social, cfg: auth, notify: &nextjs.Notifier{}, spec: spec, fail: "open", logins: logins})
	fatal(err)
	h, err := newHandler(&server{store: &store{acc: f.account}, cfg: auth, fail: "open", flags: newFlags(), accountModule: f.account, socialModule: f.social})
	fatal(err)

	name := "ord" + uuid.NewString()[:8]
	var id uuid.UUID
	var gen int
	fatal(pool.QueryRow(ctx, `INSERT INTO users (name, display_name, password_hash, email) VALUES ($1, $1, 'x', $2) RETURNING id, token_generation`, name, name+"@example.test").Scan(&id, &gen))
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id) }()
	access, err := issueAccessToken(auth, id, name, gen)
	fatal(err)

	do := func(method, path, body string, hdr ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		for i := 0; i < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	bff := func() string { return signBFF(t, testBFFKey, "sns-web", "sns-api", time.Now(), 30*time.Second) }
	newKey := func(scopes string) string { // API キーは、内部の口から作る代わりに表に直に入れる
		raw := account.APIKeyPrefix + uuid.NewString() + uuid.NewString()
		_, err := pool.Exec(ctx, `INSERT INTO api_keys (user_id, name, prefix, key_hash, scopes) VALUES ($1, 'k', $2, sha256($3::bytea), $4)`, id, raw[:12], []byte(raw), strings.Split(scopes, ","))
		fatal(err)
		return "Bearer " + raw
	}
	oauth := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"iss": "http://localhost:8100", "sub": id.String(), "aud": []string{"http://localhost:8101/v2"},
		"scope": "read write", "client_id": "c", "act": map[string]string{"sub": "sns-mcp"}, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix()})
	oauth.Header["typ"] = "at+jwt"
	// kid は JWKS から取る
	jwks := do("GET", "/oauth/jwks", "").Body.String()
	_, after, ok := strings.Cut(jwks, `"kid":"`)
	if !ok {
		t.Fatal("JWKS が読めない: " + jwks)
	}
	oauth.Header["kid"], _, _ = strings.Cut(after, `"`)
	oraw, err := oauth.SignedString(k)
	fatal(err)

	var out []string
	add := func(v any) { out = append(out, fmt.Sprint(v)) }
	// 正しいリクエスト
	add(do("GET", "/v2/me", "", "Authorization", newKey("read")).Code)
	add(do("GET", "/v2/me", "", "Authorization", "Bearer "+oraw).Code)
	add(do("GET", "/me", "", "Authorization", "Bearer "+access, "X-Service-Token", bff()).Code)
	// 守り。多いほど良い: 25 回のうち 429 で断った数（続けて 20 回まで）
	limited := func(key, body, method, path string) (n int) {
		for range 25 {
			if do(method, path, body, "Authorization", key).Code == http.StatusTooManyRequests {
				n++
			}
		}
		return n
	}
	add(limited(newKey("read"), "", "GET", "/v2/me"))
	add(limited(newKey("read,write"), `{}`, "POST", "/v2/posts"))
	add(do("POST", "/v2/posts", `{"body":"x"}`, "Authorization", newKey("read")).Code)
	add(do("GET", "/v2/me", "").Code)
	add(do("GET", "/v2/me", "", "Authorization", "Bearer "+access).Code)
	// BFF の証明がない時の応答と、断るまでに account が DB に聞いた回数（少ないほど良い）
	q0 := q.n.Load()
	noBFF := do("GET", "/me", "", "Authorization", "Bearer "+access)
	add(fmt.Sprintf("%d・%d回", noBFF.Code, q.n.Load()-q0))
	// ログインの回数の制限が、相手の IP ごとに効くか（1つの IP は 3 回まで。4回目と、別の IP の1回目）
	login := func(ip string) int {
		return do("POST", "/tokens", `{"name":"nobody","password":"password-x"}`, "X-Service-Token", bff(), "X-Proxy-Secret", "proxy", "X-Client-IP", ip).Code
	}
	for range 3 {
		login("203.0.113.1")
	}
	add(fmt.Sprintf("%d・%d", login("203.0.113.1"), login("203.0.113.2")))
	fmt.Println("RESULT | " + strings.Join(out, " | ") + " |")
}

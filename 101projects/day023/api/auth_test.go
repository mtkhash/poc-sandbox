package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"board-api/oapi"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ---- 仕様の security（DB なし） ----

// 誰でも呼べる操作。これ以外は、ログインが要らなければならない
var publicOps = map[string]bool{
	"createUser": true, "createSession": true, "createToken": true, "refreshToken": true, "revokeToken": true,
	"listPosts": true, "getPost": true, "listComments": true,
	"githubStart": true, "githubCallback": true,
}

// 仕様の既定（ルートの security）はログインが要る。操作に security を書かなければ既定が効く。
// 開けるのは publicOps だけで、それ以外に security: [] を書いていたら（開け間違い）落とす
func TestSecurityDefaultClosed(t *testing.T) {
	spec, err := oapi.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Security) == 0 {
		t.Fatal("ルートの security（既定）がない。既定で開いてしまう")
	}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			id := strings.ToLower(op.OperationID[:1]) + op.OperationID[1:] // 埋め込む時に大文字始まりになる
			effective := spec.Security
			if op.Security != nil {
				effective = *op.Security
			}
			open := len(effective) == 0
			if open != publicOps[id] {
				t.Errorf("%s %s（%s）: 誰でも呼べる=%v、期待=%v", method, path, id, open, publicOps[id])
			}
		}
	}
}

// ---- DB を使うテスト ----

var testCfg = authConfig{
	jwtSecret:  []byte("test-secret-0123456789abcdef0123456"),
	accessTTL:  5 * time.Minute,
	refreshTTL: time.Hour,
	sessionTTL: time.Hour,
}

// testAPI は、テストごとに新しいデータベースを作り、db/migrations を流して、そこにつないだAPIを返す（day14 と同じ）。
// TEST_DATABASE_URL（例: postgres://app:app@127.0.0.1:5435/board。docker compose up -d db）がなければ飛ばす。
func testAPI(t *testing.T) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_DATABASE_URL がないので、DBを使うテストは飛ばす")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	name := fmt.Sprintf("board_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name)
	})
	files, _ := filepath.Glob("../db/migrations/*.sql")
	sort.Strings(files)
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	h, err := newHandler(&server{store: &store{pool: pool}, cfg: testCfg})
	if err != nil {
		t.Fatal(err)
	}
	return h, pool
}

// call は1つのリクエストを送る。auth は "sid=…"（Cookie）か "Bearer …"（Authorization）か空
func call(t *testing.T, h http.Handler, method, path, body, auth string, out any) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case strings.HasPrefix(auth, "sid="):
		req.Header.Set("Cookie", auth)
	case strings.HasPrefix(auth, "Bearer "):
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil && rec.Code < 300 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, rec.Body)
		}
	}
	return rec
}

func register(t *testing.T, h http.Handler, name string) {
	t.Helper()
	if rec := call(t, h, "POST", "/users", fmt.Sprintf(`{"name":%q,"password":"password-of-%s"}`, name, name), "", nil); rec.Code != 201 {
		t.Fatalf("登録 %s: %d %s", name, rec.Code, rec.Body)
	}
}

func login(t *testing.T, h http.Handler, name string) string {
	t.Helper()
	rec := call(t, h, "POST", "/sessions", fmt.Sprintf(`{"name":%q,"password":"password-of-%s"}`, name, name), "", nil)
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return "sid=" + c.Value
		}
	}
	t.Fatalf("ログイン %s: %d %s", name, rec.Code, rec.Body)
	return ""
}

func tokens(t *testing.T, h http.Handler, name string) oapi.TokenPair {
	t.Helper()
	var p oapi.TokenPair
	if rec := call(t, h, "POST", "/tokens", fmt.Sprintf(`{"name":%q,"password":"password-of-%s"}`, name, name), "", &p); rec.Code != 200 {
		t.Fatalf("トークン %s: %d %s", name, rec.Code, rec.Body)
	}
	return p
}

func newPost(t *testing.T, h http.Handler, auth string) oapi.Post {
	t.Helper()
	var p oapi.Post
	if rec := call(t, h, "POST", "/posts", `{"title":"t","body":"b"}`, auth, &p); rec.Code != 201 {
		t.Fatalf("投稿: %d %s", rec.Code, rec.Body)
	}
	return p
}

func TestSessionLoginLogout(t *testing.T) {
	h, _ := testAPI(t)
	register(t, h, "alice")
	if rec := call(t, h, "POST", "/posts", `{"title":"t","body":"b"}`, "", nil); rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("ログインせずに投稿: %d %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	if rec := call(t, h, "POST", "/sessions", `{"name":"alice","password":"wrong-password"}`, "", nil); rec.Code != 401 {
		t.Errorf("違うパスワード: %d", rec.Code)
	}
	sid := login(t, h, "alice")
	p := newPost(t, h, sid)
	if p.AuthorName != "alice" {
		t.Errorf("書いた人: %q", p.AuthorName)
	}
	if rec := call(t, h, "DELETE", "/sessions/current", "", sid, nil); rec.Code != 204 {
		t.Fatalf("ログアウト: %d", rec.Code)
	}
	if rec := call(t, h, "GET", "/me", "", sid, nil); rec.Code != 401 {
		t.Errorf("ログアウトした Cookie: %d", rec.Code)
	}
}

func TestCookieWriteFromOtherOrigin(t *testing.T) {
	h, _ := testAPI(t)
	register(t, h, "alice")
	sid := login(t, h, "alice")
	req := httptest.NewRequest("POST", "/posts", strings.NewReader(`{"title":"t","body":"b"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", sid)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("別のサイトの Origin: %d", rec.Code)
	}
}

func TestAuthorization(t *testing.T) {
	h, pool := testAPI(t)
	for _, n := range []string{"alice", "bob", "carol"} {
		register(t, h, n)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE users SET role = 'admin' WHERE name = 'carol'`); err != nil {
		t.Fatal(err)
	}
	alice, bob, carol := login(t, h, "alice"), login(t, h, "bob"), login(t, h, "carol")

	p := newPost(t, h, alice)
	path := "/posts/" + p.Id.String()
	cases := []struct {
		name, method, path, body, auth string
		want                           int
	}{
		{"他人が直す", "PATCH", path, `{"title":"x"}`, bob, 403},
		{"管理者が直す", "PATCH", path, `{"title":"x"}`, carol, 403},
		{"本人が直す", "PATCH", path, `{"title":"x"}`, alice, 200},
		{"他人が消す", "DELETE", path, "", bob, 403},
		{"管理者が消す", "DELETE", path, "", carol, 204},
		{"消した後", "DELETE", path, "", alice, 404},
	}
	for _, c := range cases {
		if rec := call(t, h, c.method, c.path, c.body, c.auth, nil); rec.Code != c.want {
			t.Errorf("%s: %d（期待 %d）%s", c.name, rec.Code, c.want, rec.Body)
		}
	}
}

// 役割を下げると、セッションはすぐ効き、JWT は期限まで古い役割のまま
func TestDemotedAdmin(t *testing.T) {
	h, pool := testAPI(t)
	register(t, h, "bob")
	register(t, h, "carol")
	if _, err := pool.Exec(context.Background(), `UPDATE users SET role = 'admin' WHERE name = 'carol'`); err != nil {
		t.Fatal(err)
	}
	bob, sid, tok := login(t, h, "bob"), login(t, h, "carol"), tokens(t, h, "carol")
	if _, err := pool.Exec(context.Background(), `UPDATE users SET role = 'member' WHERE name = 'carol'`); err != nil {
		t.Fatal(err)
	}
	if rec := call(t, h, "DELETE", "/posts/"+newPost(t, h, bob).Id.String(), "", sid, nil); rec.Code != 403 {
		t.Errorf("セッション: %d", rec.Code)
	}
	if rec := call(t, h, "DELETE", "/posts/"+newPost(t, h, bob).Id.String(), "", "Bearer "+tok.AccessToken, nil); rec.Code != 204 {
		t.Errorf("下げる前の JWT: %d（期限までは管理者のまま、のはず）", rec.Code)
	}
	var fresh oapi.TokenPair
	call(t, h, "POST", "/tokens/refresh", fmt.Sprintf(`{"refreshToken":%q}`, tok.RefreshToken), "", &fresh)
	if rec := call(t, h, "DELETE", "/posts/"+newPost(t, h, bob).Id.String(), "", "Bearer "+fresh.AccessToken, nil); rec.Code != 403 {
		t.Errorf("リフレッシュ後の JWT: %d", rec.Code)
	}
}

func TestForgedJWT(t *testing.T) {
	h, _ := testAPI(t)
	register(t, h, "alice")
	tok := tokens(t, h, "alice").AccessToken
	parts := strings.Split(tok, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	admin := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), `"role":"member"`, `"role":"admin"`, 1)))
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	for name, forged := range map[string]string{
		"役割の書き換え": parts[0] + "." + admin + "." + parts[2],
		"alg: none": none + "." + admin + ".",
	} {
		if rec := call(t, h, "GET", "/me", "", "Bearer "+forged, nil); rec.Code != 401 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
}

// 使い終わったリフレッシュトークンがもう一度来たら、鎖ごと止める。同時に2回更新しても同じことが起きる（ステップ2）
func TestRefreshReuseRevokesFamily(t *testing.T) {
	h, _ := testAPI(t)
	register(t, h, "alice")
	first := tokens(t, h, "alice")
	var second oapi.TokenPair
	if rec := call(t, h, "POST", "/tokens/refresh", fmt.Sprintf(`{"refreshToken":%q}`, first.RefreshToken), "", &second); rec.Code != 200 {
		t.Fatalf("1回目: %d", rec.Code)
	}
	if rec := call(t, h, "POST", "/tokens/refresh", fmt.Sprintf(`{"refreshToken":%q}`, first.RefreshToken), "", nil); rec.Code != 401 {
		t.Errorf("使い回し: %d", rec.Code)
	}
	if rec := call(t, h, "POST", "/tokens/refresh", fmt.Sprintf(`{"refreshToken":%q}`, second.RefreshToken), "", nil); rec.Code != 401 {
		t.Errorf("同じ鎖の新しいトークン: %d（鎖ごと止まる、のはず）", rec.Code)
	}
}

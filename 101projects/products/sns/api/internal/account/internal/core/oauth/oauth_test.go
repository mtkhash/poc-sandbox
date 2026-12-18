package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// 偽物の表（day68 ステップ2）。本物（adapter/pg）と同じく、使った印は 1 回目だけ付く
type fakeStore struct {
	mu      sync.Mutex
	codes   map[string]*codeRow
	refresh map[string]*refreshRow
}

type codeRow struct {
	Code
	used bool
}

type refreshRow struct {
	Refresh
	used, revoked bool
}

func newStore() *fakeStore {
	return &fakeStore{codes: map[string]*codeRow{}, refresh: map[string]*refreshRow{}}
}

func (f *fakeStore) SaveCode(_ context.Context, c Code) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codes[string(c.Hash)] = &codeRow{Code: c}
	return nil
}

func (f *fakeStore) UseCode(_ context.Context, h []byte) (Code, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.codes[string(h)]
	if !ok {
		return Code{}, false, ErrNotFound
	}
	used := r.used
	r.used = true
	return r.Code, used, nil
}

func (f *fakeStore) SaveRefresh(_ context.Context, r Refresh) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refresh[string(r.Hash)] = &refreshRow{Refresh: r}
	return nil
}

func (f *fakeStore) UseRefresh(_ context.Context, h []byte) (Refresh, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.refresh[string(h)]
	if !ok {
		return Refresh{}, false, ErrNotFound
	}
	spent := r.used || r.revoked
	r.used = true
	return r.Refresh, spent, nil
}

func (f *fakeStore) RevokeFamily(_ context.Context, fam uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.refresh {
		if r.Family == fam {
			r.revoked = true
		}
	}
	return nil
}

type fakeDocs map[string]Document

func (d fakeDocs) Fetch(_ context.Context, u string) (Document, error) {
	doc, ok := d[u]
	if !ok {
		return Document{}, errors.New("404")
	}
	return doc, nil
}

type fakeRegistry map[string]Client

func (r fakeRegistry) Create(_ context.Context, c Client, _ string) error { r[c.ID] = c; return nil }
func (r fakeRegistry) Lookup(_ context.Context, id string) (Client, error) {
	c, ok := r[id]
	if !ok {
		return Client{}, ErrUnknownClient
	}
	return c, nil
}

type fakeSigner struct{ last Claims }

func (s *fakeSigner) Sign(c Claims) (string, error) { s.last = c; return "jwt." + c.ID, nil }

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

const (
	clientURL = "https://client.example/oauth/client.json"
	redirect  = "http://127.0.0.1:33418/callback"
	resource  = "http://127.0.0.1:8104"
	verifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk-day68-step2"
)

func challenge(v string) string {
	s := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(s[:])
}

func setup() (*Service, *fakeStore, *clock, *fakeSigner) {
	st, ck, sg := newStore(), &clock{time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}, &fakeSigner{}
	s := &Service{Issuer: "http://localhost:8100", Resources: []string{resource}, Store: st, Signer: sg, Clock: ck, RefreshTTL: 30 * 24 * time.Hour,
		Documents: fakeDocs{clientURL: {ClientID: clientURL, ClientName: "試しのクライアント", RedirectURIs: []string{"http://127.0.0.1/callback"}}},
		Registry:  fakeRegistry{}}
	return s, st, ck, sg
}

func request() Request {
	return Request{ClientID: clientURL, RedirectURI: redirect, ResponseType: "code", CodeChallenge: challenge(verifier), CodeChallengeMethod: "S256",
		Resource: resource + "/", Scope: "read", State: "xyz"}
}

func codeFrom(t *testing.T, loc string) string {
	t.Helper()
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("iss") != "http://localhost:8100" || u.Query().Get("state") != "xyz" {
		t.Fatalf("iss・state がない: %s", loc)
	}
	return u.Query().Get("code")
}

func grant(t *testing.T, s *Service) string {
	t.Helper()
	loc, err := s.Grant(context.Background(), uuid.Must(uuid.NewV7()), request(), true)
	if err != nil {
		t.Fatal(err)
	}
	return codeFrom(t, loc)
}

func exchange(s *Service, code, v string) (Tokens, error) {
	return s.Token(context.Background(), TokenRequest{GrantType: "authorization_code", Code: code, Verifier: v, ClientID: clientURL, RedirectURI: redirect, Resource: resource})
}

func wantTokenErr(t *testing.T, err error, code string) {
	t.Helper()
	var te *TokenError
	if !errors.As(err, &te) || te.Code != code {
		t.Fatalf("%s のはずが %v", code, err)
	}
}

func TestCodeFlow(t *testing.T) {
	s, _, _, sg := setup()
	tok, err := exchange(s, grant(t, s), verifier)
	if err != nil {
		t.Fatal(err)
	}
	// 宛先は正規の形（末尾の / なし）、範囲は同意したまま
	if sg.last.Audience != resource || sg.last.Scope != "read" || sg.last.ClientID != clientURL || tok.Refresh == "" || tok.ExpiresIn != 600 {
		t.Fatalf("中身が違う: %+v %+v", sg.last, tok)
	}
}

func TestPKCEMismatch(t *testing.T) {
	s, _, _, _ := setup()
	_, err := exchange(s, grant(t, s), "wrong-verifier-wrong-verifier-wrong-verifier-0000")
	wantTokenErr(t, err, "invalid_grant")
}

func TestCodeReuseRevokesFamily(t *testing.T) {
	s, _, _, _ := setup()
	code := grant(t, s)
	tok, err := exchange(s, code, verifier)
	if err != nil {
		t.Fatal(err)
	}
	_, err = exchange(s, code, verifier)
	wantTokenErr(t, err, "invalid_grant")
	// 1 回目で出した refresh も止まっている
	_, err = s.Token(context.Background(), TokenRequest{GrantType: "refresh_token", RefreshToken: tok.Refresh, ClientID: clientURL})
	wantTokenErr(t, err, "invalid_grant")
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	s, _, _, _ := setup()
	first, err := exchange(s, grant(t, s), verifier)
	if err != nil {
		t.Fatal(err)
	}
	ref := func(rt string) (Tokens, error) {
		return s.Token(context.Background(), TokenRequest{GrantType: "refresh_token", RefreshToken: rt, ClientID: clientURL})
	}
	second, err := ref(first.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ref(first.Refresh) // 使い済みをもう一度
	wantTokenErr(t, err, "invalid_grant")
	_, err = ref(second.Refresh) // 新しい方も系列ごと止まった
	wantTokenErr(t, err, "invalid_grant")
}

func TestCodeExpires(t *testing.T) {
	s, _, ck, _ := setup()
	code := grant(t, s)
	ck.t = ck.t.Add(CodeTTL + time.Second)
	_, err := exchange(s, code, verifier)
	wantTokenErr(t, err, "invalid_grant")
}

func TestRedirectMismatchDoesNotRedirect(t *testing.T) {
	s, _, _, _ := setup()
	for _, ru := range []string{"https://evil.example/callback", "http://127.0.0.1:33418/other", "http://localhost:33418/callback"} {
		r := request()
		r.RedirectURI = ru
		_, err := s.Check(context.Background(), r)
		var nr *NoRedirectError
		if !errors.As(err, &nr) {
			t.Fatalf("%s: 戻さない誤りのはずが %v", ru, err)
		}
	}
}

func TestBadRequestsRedirectWithError(t *testing.T) {
	s, _, _, _ := setup()
	cases := map[string]func(*Request){
		"invalid_target": func(r *Request) { r.Resource = "http://127.0.0.1:9999" },
		"invalid_scope":  func(r *Request) { r.Scope = "admin" },
		"invalid_request": func(r *Request) {
			r.CodeChallengeMethod = "plain"
		},
		"unsupported_response_type": func(r *Request) { r.ResponseType = "token" },
	}
	for code, mut := range cases {
		r := request()
		mut(&r)
		_, err := s.Check(context.Background(), r)
		var re *RedirectError
		if !errors.As(err, &re) || re.Code != code || !strings.HasPrefix(re.URL, redirect+"?") || !strings.Contains(re.URL, "state=xyz") {
			t.Fatalf("%s のはずが %v", code, err)
		}
	}
	r := request()
	r.Resource = ""
	if _, err := s.Check(context.Background(), r); err == nil {
		t.Fatal("resource なしが通った")
	}
}

func TestCIMDClientIDMustMatch(t *testing.T) {
	s, _, _, _ := setup()
	s.Documents = fakeDocs{clientURL: {ClientID: "https://other.example/client.json", ClientName: "x", RedirectURIs: []string{redirect}}}
	_, err := s.Check(context.Background(), request())
	var nr *NoRedirectError
	if !errors.As(err, &nr) {
		t.Fatalf("文書の client_id 違いが通った: %v", err)
	}
}

func TestDeny(t *testing.T) {
	s, _, _, _ := setup()
	loc, err := s.Grant(context.Background(), uuid.Must(uuid.NewV7()), request(), false)
	if err != nil || !strings.Contains(loc, "error=access_denied") || strings.Contains(loc, "code=") {
		t.Fatalf("拒否の戻りが違う: %s %v", loc, err)
	}
}

func TestRegister(t *testing.T) {
	s, _, _, _ := setup()
	c, _, err := s.Register(context.Background(), Registration{Name: "cli", ApplicationType: "native", RedirectURIs: []string{"http://127.0.0.1:5000/cb"}})
	if err != nil || !strings.HasPrefix(c.ID, "dcr_") {
		t.Fatal(c, err)
	}
	if _, _, err := s.Register(context.Background(), Registration{Name: "cli", RedirectURIs: []string{"http://127.0.0.1/cb"}}); err == nil {
		t.Fatal("application_type なしが通った")
	}
	if _, _, err := s.Register(context.Background(), Registration{Name: "cli", ApplicationType: "web", RedirectURIs: []string{"http://evil.example/cb"}}); err == nil {
		t.Fatal("http の外の戻り先が通った")
	}
}

// 手元のアプリの戻り先は、ループバックならポートだけ違ってよい。Claude Code の CIMD は http://localhost/callback を載せ、空いたポートで来る（day68 ステップ4）
func TestRedirectAllowedLoopbackPort(t *testing.T) {
	cases := []struct {
		registered, got string
		want            bool
	}{
		{"http://localhost/callback", "http://localhost:56297/callback", true},
		{"http://127.0.0.1/callback", "http://127.0.0.1:33418/callback", true},
		{"http://localhost/callback", "http://localhost:56297/other", false},
		{"http://localhost/callback", "http://evil.example:56297/callback", false},
		{"https://app.example/cb", "https://app.example:8443/cb", false},
	}
	for _, c := range cases {
		if got := redirectAllowed([]string{c.registered}, c.got); got != c.want {
			t.Errorf("redirectAllowed(%q, %q) = %v, want %v", c.registered, c.got, got, c.want)
		}
	}
}

// スマホのアプリの戻り先（day88 ステップ2）。native の逆ドメインのスキームだけ通す
func TestRegisterPrivateUseScheme(t *testing.T) {
	s, _, _, _ := setup()
	cases := []struct {
		appType, uri string
		want         bool
	}{
		{"native", "dev.example.snsswift:/callback", true},
		{"web", "dev.example.snsswift:/callback", false}, // web のクライアントは https だけ
		{"native", "snsswift:/callback", false},          // ドットがない（ほかのアプリとぶつかる）
		{"native", "javascript:alert(1)", false},
		{"native", "data:text/html,x", false},
		{"native", "file:///etc/passwd", false},
		{"native", "dev.example.snsswift://host/callback", false}, // RFC 8252 7.1 は / 1つの形
		{"native", "dev..example:/callback", false},
		{"native", "dev.example.snsswift:/callback#x", false},
	}
	for _, c := range cases {
		_, _, err := s.Register(context.Background(), Registration{Name: "app", ApplicationType: c.appType, RedirectURIs: []string{c.uri}})
		if (err == nil) != c.want {
			t.Errorf("Register(%s, %q) err=%v, want ok=%v", c.appType, c.uri, err, c.want)
		}
	}
	if !redirectAllowed([]string{"dev.example.snsswift:/callback"}, "dev.example.snsswift:/callback") ||
		redirectAllowed([]string{"dev.example.snsswift:/callback"}, "dev.example.snsswift:/other") {
		t.Error("スキームの戻り先は完全一致だけ")
	}
}

// Package oauth は、OAuth 2.1 の認可サーバーの決まり（day68 ステップ2）。SNS が Google の役（day29 の逆）になり、
// MCP のクライアント（Claude など）に、利用者の同意で「MCP サーバー宛て（aud）」のトークンを出す。
//
//	authorize: BFF の同意の画面が Check で確かめ、許可なら Grant で code を作る（10 分・1 回だけ）
//	token    : code ＋ PKCE の verifier → アクセストークン（JWT、10 分）＋ refresh token（使うたびに替える）
//
// 誰か（ログインの Cookie）は BFF が知っていて、ここには利用者の ID だけが来る。署名・DB・外の文書の取得は口の向こう
package oauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"sns-api/internal/account/internal/core/token"

	"github.com/google/uuid"
)

// Scopes は、出せる範囲。API キーと同じ read・write（day27）
var Scopes = []string{"read", "write"}

const (
	CodeTTL   = 10 * time.Minute
	AccessTTL = 10 * time.Minute
)

// Client は、トークンを受け取るアプリ。CIMD なら client_id は文書の URL、DCR なら表の ID
type Client struct {
	ID, Name     string
	RedirectURIs []string
}

// Document は、CIMD（Client ID Metadata Document）で取ってきた JSON の要る所
type Document struct {
	ClientID, ClientName string
	RedirectURIs         []string
}

// Documents は、client_id の URL から文書を取ってくる口（SSRF の守りは向こう側）
type Documents interface {
	Fetch(ctx context.Context, clientURL string) (Document, error)
}

// Registration は、DCR の登録の頼み
type Registration struct {
	Name, ApplicationType, TokenAuthMethod string
	RedirectURIs, GrantTypes               []string
}

// Registry は、DCR のクライアントの表
type Registry interface {
	Create(ctx context.Context, c Client, applicationType string) error
	Lookup(ctx context.Context, clientID string) (Client, error) // ないなら ErrUnknownClient
}

var ErrUnknownClient = errors.New("知らない client_id です")

// Code は、認可コードの行。Hash だけを置く
type Code struct {
	Hash                                       []byte
	Family                                     uuid.UUID
	ClientID, RedirectURI, Challenge, Resource string
	Scopes                                     []string
	UserID                                     uuid.UUID
	ExpiresAt                                  time.Time
}

// Refresh は、refresh token の行
type Refresh struct {
	Hash               []byte
	Family             uuid.UUID
	ClientID, Resource string
	Scopes             []string
	UserID             uuid.UUID
	ExpiresAt          time.Time
}

// Store は、code と refresh の表
type Store interface {
	SaveCode(ctx context.Context, c Code) error
	// UseCode は、code に使った印を付けて返す。もう使っていれば used が true（行は返す）。ないなら ErrNotFound
	UseCode(ctx context.Context, hash []byte) (c Code, used bool, err error)
	SaveRefresh(ctx context.Context, r Refresh) error
	// UseRefresh は、refresh に使った印を付けて返す。使い済みか止めた行なら spent が true。ないなら ErrNotFound
	UseRefresh(ctx context.Context, hash []byte) (r Refresh, spent bool, err error)
	RevokeFamily(ctx context.Context, family uuid.UUID) error
}

var ErrNotFound = errors.New("not found")

// Claims は、アクセストークンに焼く中身。署名（ES256）は口の向こう
type Claims struct {
	Issuer, Subject, Audience, Scope, ClientID, ID string
	// Actor は、交換したトークンの act.sub（誰の代わりに、誰が呼ぶか。RFC 8693 4.1。day68 ステップ3）。利用者が直に受け取ったものは空
	Actor               string
	IssuedAt, ExpiresAt time.Time
}

type Signer interface {
	Sign(c Claims) (string, error)
}

// Verifier は、自分が署名したアクセストークンを確かめる（署名・typ・iss・exp。宛先は呼ぶ側が見る。day68 ステップ3）
type Verifier interface {
	Verify(raw string) (Claims, error)
}

type Clock interface{ Now() time.Time }

type Service struct {
	Issuer     string   // 外から見える URL（http://localhost:8100）。認可の応答の iss（RFC 9207）とトークンの iss
	Resources  []string // トークンを出してよい宛先（MCP サーバーの URL）
	Documents  Documents
	Registry   Registry
	Store      Store
	Signer     Signer
	Clock      Clock
	RefreshTTL time.Duration
	// トークンの交換（day68 ステップ3）。Exchangers が空なら交換を受けない
	Exchangers []Exchanger
	V2Audience string // 交換で出す宛先（/v2）
	Verifier   Verifier
}

// Request は、authorize のクエリ
type Request struct {
	ClientID, RedirectURI, ResponseType, CodeChallenge, CodeChallengeMethod, Resource, Scope, State string
}

// Consent は、同意の画面に出すもの
type Consent struct {
	Client      Client
	RedirectURI string
	Scopes      []string
	Resource    string
}

// NoRedirectError は、client_id・redirect_uri が確かめられない時。戻り先が信用できないので、リダイレクトせずに画面で止める（RFC 6749 4.1.2.1）
type NoRedirectError struct{ Reason string }

func (e *NoRedirectError) Error() string { return e.Reason }

// RedirectError は、戻り先は確かだが頼みがおかしい時。error=… を付けて戻り先に返す
type RedirectError struct {
	Code, Description string
	URL               string // error・state・iss を付けた戻り先
}

func (e *RedirectError) Error() string { return e.Code + ": " + e.Description }

// Check は、authorize の頼みを確かめる。先に client と redirect_uri（だめなら戻さない）、その後で残り（だめなら error を付けて戻す）
func (s *Service) Check(ctx context.Context, r Request) (Consent, error) {
	if r.ClientID == "" {
		return Consent{}, &NoRedirectError{"client_id がありません"}
	}
	c, err := s.client(ctx, r.ClientID)
	if err != nil {
		return Consent{}, err
	}
	if r.RedirectURI == "" || !redirectAllowed(c.RedirectURIs, r.RedirectURI) {
		return Consent{}, &NoRedirectError{"redirect_uri がクライアントの登録にありません"}
	}
	fail := func(code, desc string) (Consent, error) {
		return Consent{}, &RedirectError{Code: code, Description: desc, URL: s.errorURL(r, code, desc)}
	}
	if r.ResponseType != "code" {
		return fail("unsupported_response_type", "response_type は code だけです")
	}
	if r.CodeChallengeMethod != "S256" || !validPKCE(r.CodeChallenge) {
		return fail("invalid_request", "PKCE（code_challenge と code_challenge_method=S256）が要ります")
	}
	if r.Resource == "" {
		return fail("invalid_target", "resource（トークンの宛先。MCP サーバーの URL）が要ります")
	}
	if !slices.Contains(s.Resources, canonical(r.Resource)) {
		return fail("invalid_target", "この resource にはトークンを出せません")
	}
	scopes, ok := parseScopes(r.Scope)
	if !ok {
		return fail("invalid_scope", "scope は read・write の組み合わせです")
	}
	return Consent{Client: c, RedirectURI: r.RedirectURI, Scopes: scopes, Resource: canonical(r.Resource)}, nil
}

// Grant は、同意の結果を受けて、戻り先の URL を返す。許可なら code を作り、拒否なら error=access_denied。
// 画面を出した後に頼みを書き換えられても、ここでもう一度確かめる
func (s *Service) Grant(ctx context.Context, user uuid.UUID, r Request, approve bool) (string, error) {
	c, err := s.Check(ctx, r)
	if err != nil {
		return "", err
	}
	if !approve {
		return s.errorURL(r, "access_denied", "利用者が拒否しました"), nil
	}
	raw, hash := token.New()
	err = s.Store.SaveCode(ctx, Code{Hash: hash, Family: uuid.Must(uuid.NewV7()), ClientID: c.Client.ID, RedirectURI: r.RedirectURI,
		Challenge: r.CodeChallenge, Resource: c.Resource, Scopes: c.Scopes, UserID: user, ExpiresAt: s.Clock.Now().Add(CodeTTL)})
	if err != nil {
		return "", err
	}
	q := url.Values{"code": {raw}, "iss": {s.Issuer}}
	if r.State != "" {
		q.Set("state", r.State)
	}
	return withQuery(r.RedirectURI, q), nil
}

func (s *Service) errorURL(r Request, code, desc string) string {
	q := url.Values{"error": {code}, "error_description": {desc}, "iss": {s.Issuer}}
	if r.State != "" {
		q.Set("state", r.State)
	}
	return withQuery(r.RedirectURI, q)
}

func withQuery(base string, q url.Values) string {
	u, _ := url.Parse(base)
	v := u.Query()
	for k, vs := range q {
		v[k] = vs
	}
	u.RawQuery = v.Encode()
	return u.String()
}

// client は、client_id からクライアントを知る。URL の形なら CIMD（文書を取りに行く）、そうでなければ DCR の表
func (s *Service) client(ctx context.Context, id string) (Client, error) {
	if !strings.HasPrefix(id, "https://") && !strings.HasPrefix(id, "http://") {
		c, err := s.Registry.Lookup(ctx, id)
		if errors.Is(err, ErrUnknownClient) {
			return Client{}, &NoRedirectError{ErrUnknownClient.Error()}
		}
		return c, err
	}
	u, err := url.Parse(id)
	if err != nil || u.Host == "" || u.Fragment != "" || u.User != nil || u.Path == "" || u.Path == "/" {
		return Client{}, &NoRedirectError{"client_id の URL は、パスのある https の URL にしてください"}
	}
	if u.Scheme != "https" {
		return Client{}, &NoRedirectError{"client_id の URL は https だけです"}
	}
	d, err := s.Documents.Fetch(ctx, id)
	if err != nil {
		return Client{}, &NoRedirectError{"client_id の文書を取れません: " + err.Error()}
	}
	// 文書の client_id が、取りに行った URL と完全に同じか（別のクライアントの文書を指す URL を名乗らせない）
	if d.ClientID != id {
		return Client{}, &NoRedirectError{"client_id の文書の client_id が URL と違います"}
	}
	if d.ClientName == "" || len(d.RedirectURIs) == 0 {
		return Client{}, &NoRedirectError{"client_id の文書に client_name・redirect_uris がありません"}
	}
	return Client{ID: id, Name: d.ClientName, RedirectURIs: d.RedirectURIs}, nil
}

// redirectAllowed は、戻り先が登録と完全に同じか。ただし 127.0.0.1・[::1]・localhost は、ポートだけ違ってよい（RFC 8252 7.3。手元のアプリは空いたポートで待つ）。
// localhost は RFC 8252 では勧めていないが、Claude Code の CIMD の文書が http://localhost/callback を載せ、localhost:<空いたポート> で来るので許す（day68 ステップ4）
func redirectAllowed(registered []string, got string) bool {
	if slices.Contains(registered, got) {
		return true
	}
	g, err := url.Parse(got)
	if err != nil || g.Scheme != "http" || !slices.Contains([]string{"127.0.0.1", "::1", "localhost"}, g.Hostname()) {
		return false
	}
	for _, r := range registered {
		u, err := url.Parse(r)
		if err == nil && u.Scheme == g.Scheme && u.Hostname() == g.Hostname() && u.Path == g.Path && u.RawQuery == g.RawQuery {
			return true
		}
	}
	return false
}

// privateUseScheme は、逆ドメインの形のスキーム（dev.example.app:/callback）か（day88 ステップ2）。
// http・https・javascript・data・file などの既知のスキームはドットを含まないので、ここで弾かれる
func privateUseScheme(u *url.URL) bool {
	s := u.Scheme
	if !strings.Contains(s, ".") || u.Opaque != "" || u.Host != "" || !strings.HasPrefix(u.Path, "/") {
		return false
	}
	for _, p := range strings.Split(s, ".") {
		if p == "" {
			return false
		}
	}
	return true
}

// canonical は、resource の正規の形（末尾の / を外す。仕様の canonical URI）
func canonical(r string) string { return strings.TrimSuffix(r, "/") }

// parseScopes は、空白区切りの scope を確かめる。空なら read だけ（読むだけが既定）
func parseScopes(s string) ([]string, bool) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return []string{"read"}, true
	}
	out := []string{}
	for _, x := range f {
		if !slices.Contains(Scopes, x) {
			return nil, false
		}
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	slices.Sort(out)
	return out, true
}

// validPKCE は、code_challenge が SHA-256 の base64url（43 文字）か
func validPKCE(c string) bool {
	b, err := base64.RawURLEncoding.DecodeString(c)
	return err == nil && len(b) == sha256.Size
}

// ---- token の窓口 ----

type TokenRequest struct {
	GrantType, Code, Verifier, RedirectURI, ClientID, Resource, RefreshToken, Scope string
	// トークンの交換（day68 ステップ3）。ClientSecret は Basic か本文から
	ClientSecret, SubjectToken, SubjectTokenType, Audience string
}

type Tokens struct {
	Access, Refresh, Scope string
	ExpiresIn              int
	IssuedTokenType        string // 交換の時だけ（RFC 8693 2.2.1）
}

// TokenError は、token の窓口の失敗（RFC 6749 5.2 の error）
type TokenError struct{ Code, Description string }

func (e *TokenError) Error() string { return e.Code + ": " + e.Description }

func tokenErr(code, desc string) error { return &TokenError{code, desc} }

func (s *Service) Token(ctx context.Context, r TokenRequest) (Tokens, error) {
	switch r.GrantType {
	case "authorization_code":
		return s.exchangeCode(ctx, r)
	case "refresh_token":
		return s.refresh(ctx, r)
	case GrantTokenExchange:
		return s.exchange(r)
	default:
		return Tokens{}, tokenErr("unsupported_grant_type", "grant_type は authorization_code・refresh_token・token-exchange です")
	}
}

func (s *Service) exchangeCode(ctx context.Context, r TokenRequest) (Tokens, error) {
	if r.Code == "" || r.Verifier == "" || r.ClientID == "" || r.RedirectURI == "" {
		return Tokens{}, tokenErr("invalid_request", "code・code_verifier・client_id・redirect_uri が要ります")
	}
	c, used, err := s.Store.UseCode(ctx, token.Hash(r.Code))
	if errors.Is(err, ErrNotFound) {
		return Tokens{}, tokenErr("invalid_grant", "code が正しくありません")
	}
	if err != nil {
		return Tokens{}, err
	}
	if used {
		// 2 回目。code が盗まれて先に使われたかもしれないので、この code から出したものを止める（OAuth 2.1 4.1.3）
		if err := s.Store.RevokeFamily(ctx, c.Family); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, tokenErr("invalid_grant", "code はもう使われています")
	}
	if s.Clock.Now().After(c.ExpiresAt) {
		return Tokens{}, tokenErr("invalid_grant", "code の期限が切れています")
	}
	if c.ClientID != r.ClientID || c.RedirectURI != r.RedirectURI {
		return Tokens{}, tokenErr("invalid_grant", "client_id・redirect_uri が authorize の時と違います")
	}
	if r.Resource != "" && canonical(r.Resource) != c.Resource {
		return Tokens{}, tokenErr("invalid_target", "resource が authorize の時と違います")
	}
	sum := sha256.Sum256([]byte(r.Verifier))
	if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(c.Challenge)) != 1 {
		return Tokens{}, tokenErr("invalid_grant", "code_verifier が code_challenge と合いません")
	}
	return s.issue(ctx, c.Family, c.ClientID, c.Resource, c.Scopes, c.UserID)
}

func (s *Service) refresh(ctx context.Context, r TokenRequest) (Tokens, error) {
	if r.RefreshToken == "" || r.ClientID == "" {
		return Tokens{}, tokenErr("invalid_request", "refresh_token・client_id が要ります")
	}
	old, spent, err := s.Store.UseRefresh(ctx, token.Hash(r.RefreshToken))
	if errors.Is(err, ErrNotFound) {
		return Tokens{}, tokenErr("invalid_grant", "refresh_token が正しくありません")
	}
	if err != nil {
		return Tokens{}, err
	}
	if spent {
		// 使い済みが来た = 誰かが写しを持っている。本物と偽物の区別はつかないので、系列ごと止める（BFF のリフレッシュトークンと同じ。day25）
		if err := s.Store.RevokeFamily(ctx, old.Family); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, tokenErr("invalid_grant", "refresh_token はもう使われています（系列ごと止めました）")
	}
	if s.Clock.Now().After(old.ExpiresAt) {
		return Tokens{}, tokenErr("invalid_grant", "refresh_token の期限が切れています")
	}
	if old.ClientID != r.ClientID {
		return Tokens{}, tokenErr("invalid_grant", "別のクライアントの refresh_token です")
	}
	if r.Resource != "" && canonical(r.Resource) != old.Resource {
		return Tokens{}, tokenErr("invalid_target", "resource が最初の同意と違います")
	}
	scopes := old.Scopes
	if r.Scope != "" { // 狭めるのはよい。広げるには同意をやり直す
		want, ok := parseScopes(r.Scope)
		if !ok || slices.ContainsFunc(want, func(x string) bool { return !slices.Contains(old.Scopes, x) }) {
			return Tokens{}, tokenErr("invalid_scope", "最初に同意した範囲より広げられません")
		}
		scopes = want
	}
	return s.issue(ctx, old.Family, old.ClientID, old.Resource, scopes, old.UserID)
}

func (s *Service) issue(ctx context.Context, family uuid.UUID, clientID, resource string, scopes []string, user uuid.UUID) (Tokens, error) {
	now := s.Clock.Now()
	scope := strings.Join(scopes, " ")
	access, err := s.Signer.Sign(Claims{Issuer: s.Issuer, Subject: user.String(), Audience: resource, Scope: scope, ClientID: clientID,
		ID: uuid.Must(uuid.NewV7()).String(), IssuedAt: now, ExpiresAt: now.Add(AccessTTL)})
	if err != nil {
		return Tokens{}, err
	}
	raw, hash := token.New()
	if err := s.Store.SaveRefresh(ctx, Refresh{Hash: hash, Family: family, ClientID: clientID, Resource: resource, Scopes: scopes, UserID: user,
		ExpiresAt: now.Add(s.RefreshTTL)}); err != nil {
		return Tokens{}, err
	}
	return Tokens{Access: access, Refresh: raw, Scope: scope, ExpiresIn: int(AccessTTL.Seconds())}, nil
}

// ---- 動的なクライアント登録（RFC 7591） ----

// RegisterError は、登録の失敗（invalid_redirect_uri・invalid_client_metadata）
type RegisterError struct{ Code, Description string }

func (e *RegisterError) Error() string { return e.Code + ": " + e.Description }

func (s *Service) Register(ctx context.Context, r Registration) (Client, string, error) {
	bad := func(code, desc string) (Client, string, error) { return Client{}, "", &RegisterError{code, desc} }
	if r.ApplicationType != "native" && r.ApplicationType != "web" {
		return bad("invalid_client_metadata", "application_type（native・web）が要ります")
	}
	if n := len([]rune(r.Name)); n == 0 || n > 100 {
		return bad("invalid_client_metadata", "client_name（1〜100 文字）が要ります")
	}
	if r.TokenAuthMethod != "" && r.TokenAuthMethod != "none" {
		return bad("invalid_client_metadata", "token_endpoint_auth_method は none だけです（公開クライアント）")
	}
	for _, g := range r.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return bad("invalid_client_metadata", "grant_types は authorization_code・refresh_token だけです")
		}
	}
	if len(r.RedirectURIs) == 0 || len(r.RedirectURIs) > 10 {
		return bad("invalid_redirect_uri", "redirect_uris を 1〜10 個")
	}
	for _, u := range r.RedirectURIs {
		if !registrableRedirect(u, r.ApplicationType == "native") {
			return bad("invalid_redirect_uri", "redirect_uri は https か、http の 127.0.0.1・localhost か、native ならドットを含む自分のスキーム（例 com.example.app:/callback）だけです: "+u)
		}
	}
	raw, _ := token.New()
	c := Client{ID: "dcr_" + raw[:22], Name: r.Name, RedirectURIs: r.RedirectURIs}
	if err := s.Registry.Create(ctx, c, r.ApplicationType); err != nil {
		return Client{}, "", err
	}
	return c, r.ApplicationType, nil
}

func registrableRedirect(raw string, native bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Fragment != "" {
		return false
	}
	// スマホのアプリの戻り先（day88 ステップ2）。RFC 8252 7.1 の private-use URI スキーム。
	// OS がこのスキームを持つアプリに URL を返す。ほかのアプリと名前がぶつからないよう、持ち主のドメインを逆にした形（ドットを含む）だけ許す。
	// 照合は完全一致（redirectAllowed）。横取りされても、code は PKCE の verifier なしではトークンに換えられない
	if native && privateUseScheme(u) {
		return true
	}
	if u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		return h == "127.0.0.1" || h == "localhost" || h == "::1"
	}
	return false
}

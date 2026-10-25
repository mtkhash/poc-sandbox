// Package account は、アカウントのモジュールの口（day36）。誰か（登録・ログイン・Google・API キー・パスワードのリセット・メールの確認）を持つ。
// 中身（core・adapter）は account/internal の下にあり、Go のコンパイラが、このパッケージの外からの import を止める。
// 外（package main）が使えるのは、ここで宣言した Deps・Module・型の別名だけ
package account

import (
	"context"
	"errors"
	"net/http"
	"time"

	"sns-api/internal/account/internal/adapter/google"
	"sns-api/internal/account/internal/adapter/httpapi"
	"sns-api/internal/account/internal/adapter/password"
	"sns-api/internal/account/internal/adapter/pg"
	coreaccount "sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/apikey"
	"sns-api/internal/account/internal/core/identity"
	"sns-api/internal/account/internal/core/reset"
	"sns-api/internal/account/internal/core/verify"
	"sns-api/internal/shared/httpenv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User・Tokens は、package main の JWT の部品（auth.go）が満たす口の型。中の定義は core にある
type (
	User   = coreaccount.User
	Tokens = coreaccount.Tokens
)

// Limiter は、回数の制限。trusted は端末の印があるか（名前ごとの上限を見ない）
type Limiter interface {
	Allow(ctx context.Context, key, ip string, trusted bool) (time.Duration, error)
}

type Mailer interface {
	Send(to, subject, body string) error
}

type Pwned interface {
	Count(ctx context.Context, password string) (int, error)
}

// Google は、Google でのログインの設定。Deps.Google が nil なら使わない
type Google struct {
	Issuer, ClientID string
	HTTP             *http.Client
}

type Deps struct {
	Pool       *pgxpool.Pool
	Env        httpenv.Env
	Tokens     Tokens
	Logins     Limiter // ログイン
	Mails      Limiter // メールを送る回数（リセットと確認で同じバケツ）
	Mail       Mailer
	Pwned      Pwned // nil なら照らさない
	Google     *Google
	AppURL     string
	RefreshTTL time.Duration
}

// Module は、この機能の HTTP の口。server が埋め込んで、StrictServerInterface の該当の操作を満たす
type Module struct {
	keys                 *apikey.Service
	acct                 *pg.Account
	*httpapi.ResetAPI    // パスワードのリセット
	*httpapi.VerifyAPI   // メールの確認と変更
	*httpapi.AccountAPI  // 登録・ログイン・リフレッシュトークン
	*httpapi.IdentityAPI // Google でのログインとひも付け
	*httpapi.APIKeyAPI   // API キー
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// nameLimiter は、Limiter を、core の（key と IP で数える）Limiter として見せる。端末の印は使わない
type nameLimiter struct{ l Limiter }

func (n nameLimiter) Allow(ctx context.Context, key, ip string) (time.Duration, error) {
	return n.l.Allow(ctx, key, ip, false)
}

// startEmail は、登録の時に書かれたメールの確認を、verify で始める
type startEmail struct{ svc *verify.Service }

func (s startEmail) Start(ctx context.Context, u coreaccount.User, email, ip string) error {
	return s.svc.Start(ctx, verify.User{ID: u.ID, Name: u.Name}, email, ip)
}

// verifyPasswords は、パスワードの照合（account.Passwords）を verify.Passwords として見せる
type verifyPasswords struct{ p coreaccount.Passwords }

func (v verifyPasswords) Check(ctx context.Context, name, pw string) (verify.User, bool, error) {
	u, ok, err := v.p.Check(ctx, name, pw)
	return verify.User{ID: u.ID, Name: u.Name}, ok, err
}

// loginSessions は、Google でログインした利用者に、account で組を作る
type loginSessions struct{ svc *coreaccount.Service }

func (l loginSessions) Login(ctx context.Context, u identity.User) (identity.Tokens, error) {
	p, err := l.svc.Session(ctx, coreaccount.User{ID: u.ID, Name: u.Name})
	return identity.Tokens{Access: p.Access, Refresh: p.Refresh, ExpiresIn: p.ExpiresIn}, err
}

func New(d Deps) *Module {
	pool := d.Pool
	// 使わない設定の口は nil のままにする（nil の具象型を入れると、nil でない口になる）
	var pwned interface {
		Count(ctx context.Context, password string) (int, error)
	}
	if d.Pwned != nil {
		pwned = d.Pwned
	}
	acct := &pg.Account{Pool: pool}
	passwords := password.Bcrypt{ByName: acct.ByName}
	mails := nameLimiter{d.Mails}

	resetSvc := &reset.Service{Users: &pg.Reset{Pool: pool}, Mail: d.Mail, Pwned: pwned, Passwords: passwords, Limiter: mails, Clock: systemClock{}, AppURL: d.AppURL}
	verifySvc := &verify.Service{Emails: &pg.Verify{Pool: pool}, Mail: d.Mail, Passwords: verifyPasswords{passwords}, MailLimit: mails, LoginLimit: nameLimiter{d.Logins},
		Clock: systemClock{}, AppURL: d.AppURL}
	accountSvc := &coreaccount.Service{Users: acct, Sessions: &pg.Sessions{Pool: pool}, Passwords: passwords, Pwned: pwned, Limiter: d.Logins,
		Tokens: d.Tokens, Emails: startEmail{verifySvc}, Clock: systemClock{}, RefreshTTL: d.RefreshTTL}
	identitySvc := &identity.Service{Users: &pg.Identity{Pool: pool}, Sessions: loginSessions{accountSvc}}
	if g := d.Google; g != nil {
		identitySvc.IdP = google.New(g.Issuer, g.ClientID, g.HTTP)
	}
	verifyCaller := func(ctx context.Context) (verify.User, error) {
		c, err := d.Env.Caller(ctx)
		return verify.User{ID: c.ID, Name: c.Name}, err
	}
	keys := &apikey.Service{Keys: &pg.APIKey{Pool: pool}}
	return &Module{
		keys: keys, acct: acct,
		ResetAPI:    &httpapi.ResetAPI{Core: resetSvc, ClientIP: d.Env.ClientIP},
		VerifyAPI:   &httpapi.VerifyAPI{Core: verifySvc, Caller: verifyCaller, ClientIP: d.Env.ClientIP},
		AccountAPI:  &httpapi.AccountAPI{Core: accountSvc, Env: d.Env},
		IdentityAPI: &httpapi.IdentityAPI{Core: identitySvc, Env: d.Env},
		APIKeyAPI:   &httpapi.APIKeyAPI{Core: keys, Env: d.Env},
	}
}

// ---- 認証のミドルウェア（package main）が使う口。前は、main が api_keys と users.token_generation を直接引いていた（day36） ----

// APIKeyPrefix は、API キーの頭の印。JWT と見分ける
const APIKeyPrefix = apikey.Prefix

type KeyOwner = apikey.Owner

var (
	ErrKeyInvalid = apikey.ErrInvalid       // 取り消された・知らないキー
	ErrUserGone   = coreaccount.ErrNotFound // 利用者がいない（消された）
)

// AuthenticateKey は、API キー（sns_…）の持ち主を返す
func (m *Module) AuthenticateKey(ctx context.Context, raw string) (KeyOwner, error) {
	return m.keys.Authenticate(ctx, raw)
}

// TokenGeneration は、JWT の世代の確認に使う、利用者の今の世代
func (m *Module) TokenGeneration(ctx context.Context, userID uuid.UUID) (int, error) {
	gen, err := m.acct.Generation(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrUserGone
	}
	return gen, err
}

package main

// core に差す部品の組み立て（day35）。core が宣言したインターフェースを、adapter と、今の package main の部品（認証・回数の制限）で満たす。
// 認証のミドルウェア・回数の制限・計装は package main に残っている（機能ではなく、全部の操作にかかる所）。ここはその境目の薄い包み

import (
	"cmp"
	"context"
	"os"
	"time"

	"sns-api/internal/adapter/claude"
	"sns-api/internal/adapter/google"
	"sns-api/internal/adapter/hibp"
	"sns-api/internal/adapter/httpapi"
	"sns-api/internal/adapter/nextjs"
	"sns-api/internal/adapter/password"
	"sns-api/internal/adapter/pg"
	"sns-api/internal/adapter/smtp"
	"sns-api/internal/core/account"
	"sns-api/internal/core/ai"
	"sns-api/internal/core/apikey"
	"sns-api/internal/core/caller"
	"sns-api/internal/core/follow"
	"sns-api/internal/core/identity"
	"sns-api/internal/core/post"
	"sns-api/internal/core/reset"
	"sns-api/internal/core/user"
	"sns-api/internal/core/verify"

	"github.com/jackc/pgx/v5/pgxpool"
)

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// nameLimiter は、loginLimiter（名前と IP で数える）を、core の Limiter（key と IP で数える）として見せる。端末の印（trusted）は使わない
type nameLimiter struct{ l *loginLimiter }

func (n nameLimiter) Allow(ctx context.Context, key, ip string) (time.Duration, error) {
	return n.l.allow(ctx, key, ip, false)
}

// loginRate は、loginLimiter を account.Limiter として見せる。端末の印がある時は、名前ごとの上限を見ない
type loginRate struct{ l *loginLimiter }

func (r loginRate) Allow(ctx context.Context, name, ip string, trusted bool) (time.Duration, error) {
	return r.l.allow(ctx, name, ip, trusted)
}

// jwtTokens は、JWT でアクセストークンと端末の印を作る（auth.go）。認証のミドルウェアが同じ鍵で確かめる
type jwtTokens struct{ cfg authConfig }

func (j jwtTokens) Access(u account.User, generation int) (string, error) {
	return issueAccessToken(j.cfg, u.ID, u.Name, generation)
}
func (j jwtTokens) Device(name string) (string, error) { return issueDeviceToken(j.cfg, name) }
func (j jwtTokens) Trusted(device *string, name string) bool {
	return trustedDevice(j.cfg, device, name)
}
func (j jwtTokens) AccessTTL() time.Duration { return j.cfg.accessTTL }

// startEmail は、登録の時に書かれたメールの確認を、core/verify で始める
type startEmail struct{ svc *verify.Service }

func (s startEmail) Start(ctx context.Context, u account.User, email, ip string) error {
	return s.svc.Start(ctx, verify.User{ID: u.ID, Name: u.Name}, email, ip)
}

// verifyPasswords は、パスワードの照合（account.Passwords）を verify.Passwords として見せる
type verifyPasswords struct{ p account.Passwords }

func (v verifyPasswords) Check(ctx context.Context, name, pw string) (verify.User, bool, error) {
	u, ok, err := v.p.Check(ctx, name, pw)
	return verify.User{ID: u.ID, Name: u.Name}, ok, err
}

// loginSessions は、Google でログインした利用者に、core/account で組を作る
type loginSessions struct{ svc *account.Service }

func (l loginSessions) Login(ctx context.Context, u identity.User) (identity.Tokens, error) {
	p, err := l.svc.Session(ctx, account.User{ID: u.ID, Name: u.Name})
	return identity.Tokens{Access: p.Access, Refresh: p.Refresh, ExpiresIn: p.ExpiresIn}, err
}

// callerOf は、リクエストを送った人（ログインしていなければエラー）。認証のミドルウェアが ctx に入れたもの
func callerOf(ctx context.Context) (caller.Caller, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return caller.Caller{}, err
	}
	return caller.Caller{ID: p.id, Name: p.name}, nil
}

func verifyCaller(ctx context.Context) (verify.User, error) {
	c, err := callerOf(ctx)
	return verify.User{ID: c.ID, Name: c.Name}, err
}

// deps は、組み立てに要る部品（package main が持つもの）
type deps struct {
	pool   *pgxpool.Pool
	cfg    authConfig
	notify *nextjs.Notifier
	pwned  *hibp.Checker    // 照らさない設定なら nil
	google *google.Verifier // Google でのログインを使わない設定なら nil
	claude *claude.Claude   // AI を使わない設定なら nil
	rs     *redisBuckets
	fail   failMode
	logins *loginLimiter
}

// features は、core に移した機能の組み立ての結果。server に埋め込む
type features struct {
	reset    *httpapi.ResetAPI
	verify   *httpapi.VerifyAPI
	follow   *httpapi.FollowAPI
	user     *httpapi.UserAPI
	post     *httpapi.PostAPI
	ai       *httpapi.AIAPI
	account  *httpapi.AccountAPI
	identity *httpapi.IdentityAPI
	apikey   *httpapi.APIKeyAPI
}

func newFeatures(d deps) *features {
	pool := d.pool
	env := httpapi.Env{Caller: callerOf, Viewer: viewerID, ClientIP: clientIP}
	mailer := &smtp.Mailer{Addr: cmp.Or(os.Getenv("SMTP_ADDR"), "mailpit:1025"), From: cmp.Or(os.Getenv("MAIL_FROM"), "no-reply@sns.localhost")}
	appURL := cmp.Or(os.Getenv("APP_URL"), "http://localhost:8100")
	// メールを送る回数（day31 ステップ4・day32）。宛先ごとに続けて3回、その後は10分に1回。IP ごとに続けて10回、その後は1分に1回。リセットと確認で同じバケツ
	mails := nameLimiter{newLoginLimiter("mail", time.Minute, 10, 10*time.Minute, 3, d.rs, d.fail)}

	// 使わない設定の口は nil のままにする（nil の *hibp.Checker を入れると、nil でない口になる）
	var pwned interface {
		Count(ctx context.Context, password string) (int, error)
	}
	if d.pwned != nil {
		pwned = d.pwned
	}
	acct := &pg.Account{Pool: pool}
	passwords := password.Bcrypt{ByName: acct.ByName}

	resetSvc := &reset.Service{Users: &pg.Reset{Pool: pool}, Mail: mailer, Pwned: pwned, Passwords: passwords, Limiter: mails, Clock: systemClock{}, AppURL: appURL}
	verifySvc := &verify.Service{Emails: &pg.Verify{Pool: pool}, Mail: mailer, Passwords: verifyPasswords{passwords}, MailLimit: mails, LoginLimit: nameLimiter{d.logins},
		Clock: systemClock{}, AppURL: appURL}
	accountSvc := &account.Service{Users: acct, Sessions: &pg.Sessions{Pool: pool}, Passwords: passwords, Pwned: pwned, Limiter: loginRate{d.logins},
		Tokens: jwtTokens{d.cfg}, Emails: startEmail{verifySvc}, Clock: systemClock{}, RefreshTTL: d.cfg.refreshTTL}
	identitySvc := &identity.Service{Users: &pg.Identity{Pool: pool}, Sessions: loginSessions{accountSvc}}
	if d.google != nil {
		identitySvc.IdP = d.google
	}
	followSvc := &follow.Service{Follows: &pg.Follow{Pool: pool}, Notify: d.notify}
	userSvc := &user.Service{Users: &pg.User{Pool: pool}, Notify: d.notify}
	// claude が nil の時は口を nil のままにする
	aiSvc := &ai.Service{Posts: &pg.AIPosts{Pool: pool}}
	if d.claude != nil {
		aiSvc.Moderator, aiSvc.Summarizer = d.claude, d.claude
	}
	postSvc := &post.Service{Posts: &pg.Post{Pool: pool}, Moderator: aiSvc, Notify: d.notify}
	return &features{
		reset:    &httpapi.ResetAPI{Core: resetSvc, ClientIP: clientIP},
		verify:   &httpapi.VerifyAPI{Core: verifySvc, Caller: verifyCaller, ClientIP: clientIP},
		follow:   &httpapi.FollowAPI{Core: followSvc, Env: env},
		user:     &httpapi.UserAPI{Core: userSvc, Env: env},
		post:     &httpapi.PostAPI{Core: postSvc, Env: env},
		ai:       &httpapi.AIAPI{Core: aiSvc, Env: env},
		account:  &httpapi.AccountAPI{Core: accountSvc, Env: env},
		identity: &httpapi.IdentityAPI{Core: identitySvc, Env: env},
		apikey:   &httpapi.APIKeyAPI{Core: &apikey.Service{Keys: &pg.APIKey{Pool: pool}}, Env: env},
	}
}

package main

// core に差す部品の組み立て（day35）。core が宣言したインターフェースを、今の package main の部品で満たすための薄い包み。
// 機能を internal/adapter に移し終えたら、この包みも adapter 側に移る

import (
	"cmp"
	"context"
	"os"
	"time"

	"sns-api/internal/adapter/claude"
	"sns-api/internal/adapter/httpapi"
	"sns-api/internal/adapter/nextjs"
	"sns-api/internal/adapter/pg"
	"sns-api/internal/adapter/smtp"
	"sns-api/internal/core/ai"
	"sns-api/internal/core/caller"
	"sns-api/internal/core/follow"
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

// pwnedFor は、パスワードを NFC にそろえてから漏えい済みか照らす
type pwnedFor struct{ p *pwnedChecker }

func (w pwnedFor) Count(ctx context.Context, pw string) (int, error) {
	return w.p.count(ctx, normalizePassword(pw))
}

type bcryptPasswords struct{}

func (bcryptPasswords) Hash(pw string) (string, error) { return hashPassword(pw) }

// storePasswords は、名前とパスワードが合うかを、今のログインと同じ checkPassword で確かめる
type storePasswords struct{ st *store }

func (w storePasswords) Check(ctx context.Context, name, pw string) (verify.User, bool, error) {
	u, ok, err := checkPassword(ctx, w.st, name, pw)
	return verify.User{ID: u.Id, Name: u.Name}, ok, err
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

// features は、core に移した機能の組み立ての結果
type features struct {
	post      *httpapi.PostAPI
	ai        *httpapi.AIAPI
	reset     *httpapi.ResetAPI
	verify    *httpapi.VerifyAPI
	follow    *httpapi.FollowAPI
	user      *httpapi.UserAPI
	verifySvc *verify.Service // 登録の時に、メールの確認を始める
}

// deps は、組み立てに要る部品（package main が持つもの）
type deps struct {
	pool   *pgxpool.Pool
	st     *store
	notify *nextjs.Notifier
	pwned  *pwnedChecker
	rs     *redisBuckets
	fail   failMode
	logins *loginLimiter
	claude *claude.Claude // AI を使わない設定なら nil
}

func newFeatures(d deps) *features {
	pool, st, notify, pwned, rs, fail, logins := d.pool, d.st, d.notify, d.pwned, d.rs, d.fail, d.logins
	env := httpapi.Env{Caller: callerOf, Viewer: viewerID, ClientIP: clientIP}
	mailer := &smtp.Mailer{Addr: cmp.Or(os.Getenv("SMTP_ADDR"), "mailpit:1025"), From: cmp.Or(os.Getenv("MAIL_FROM"), "no-reply@sns.localhost")}
	appURL := cmp.Or(os.Getenv("APP_URL"), "http://localhost:8100")
	// メールを送る回数（day31 ステップ4・day32）。宛先ごとに続けて3回、その後は10分に1回。IP ごとに続けて10回、その後は1分に1回。リセットと確認で同じバケツ
	mails := nameLimiter{newLoginLimiter("mail", time.Minute, 10, 10*time.Minute, 3, rs, fail)}

	var p reset.Pwned // 使わない設定なら nil のまま（nil の *pwnedChecker を入れると、nil でない口になる）
	if pwned != nil {
		p = pwnedFor{pwned}
	}
	resetSvc := &reset.Service{Users: &pg.Reset{Pool: pool}, Mail: mailer, Pwned: p, Passwords: bcryptPasswords{}, Limiter: mails, Clock: systemClock{}, AppURL: appURL}
	verifySvc := &verify.Service{Emails: &pg.Verify{Pool: pool}, Mail: mailer, Passwords: storePasswords{st}, MailLimit: mails, LoginLimit: nameLimiter{logins},
		Clock: systemClock{}, AppURL: appURL}
	followSvc := &follow.Service{Follows: &pg.Follow{Pool: pool}, Notify: notify}
	userSvc := &user.Service{Users: &pg.User{Pool: pool}, Notify: notify}
	// claude が nil の時は口を nil のままにする（nil の *claude.Claude を入れると、nil でない口になる）
	aiSvc := &ai.Service{Posts: &pg.AIPosts{Pool: pool}}
	if d.claude != nil {
		aiSvc.Moderator, aiSvc.Summarizer = d.claude, d.claude
	}
	postSvc := &post.Service{Posts: &pg.Post{Pool: pool}, Moderator: aiSvc, Notify: notify}
	return &features{
		reset:     &httpapi.ResetAPI{Core: resetSvc, ClientIP: clientIP},
		verify:    &httpapi.VerifyAPI{Core: verifySvc, Caller: verifyCaller, ClientIP: clientIP},
		follow:    &httpapi.FollowAPI{Core: followSvc, Env: env},
		user:      &httpapi.UserAPI{Core: userSvc, Env: env},
		post:      &httpapi.PostAPI{Core: postSvc, Env: env},
		ai:        &httpapi.AIAPI{Core: aiSvc, Env: env},
		verifySvc: verifySvc,
	}
}

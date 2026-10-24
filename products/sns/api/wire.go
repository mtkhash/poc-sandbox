package main

// core に差す部品の組み立て（day35）。core が宣言したインターフェースを、今の package main の部品で満たすための薄い包み。
// 機能を internal/adapter に移し終えたら、この包みも adapter 側に移る

import (
	"cmp"
	"context"
	"os"
	"time"

	"sns-api/internal/adapter/httpapi"
	"sns-api/internal/adapter/pg"
	"sns-api/internal/adapter/smtp"
	"sns-api/internal/core/reset"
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

// callerOf は、リクエストを送った人（ログインしていなければエラー）
func callerOf(ctx context.Context) (verify.User, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return verify.User{}, err
	}
	return verify.User{ID: p.id, Name: p.name}, nil
}

// emailFeatures は、パスワードのリセットとメールの確認の core・adapter を組み立てる
func emailFeatures(pool *pgxpool.Pool, st *store, pwned *pwnedChecker, rs *redisBuckets, fail failMode, logins *loginLimiter) (*httpapi.Reset, *httpapi.Verify, *verify.Service) {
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
	return &httpapi.Reset{Core: resetSvc, ClientIP: clientIP},
		&httpapi.Verify{Core: verifySvc, Caller: callerOf, ClientIP: clientIP},
		verifySvc
}

// Package resetpw は、「パスワードのリセット」の縦の1切れ。HTTP・決まり・SQL・メールの文面が、この1つのパッケージに全部ある。
// 外の相手のうち、差し替えたいもの（表・メール・漏えい済み・回数・時計）だけ、ここで小さなインターフェースとして宣言する（使う側で定義する Go の慣習）
package resetpw

import (
	"context"
	"net/http"
	"time"
)

const ttl = 30 * time.Minute

type user struct{ id, name, email string }

type store interface {
	userByEmail(ctx context.Context, email string) (user, error) // いなければ errNotFound
	createReset(ctx context.Context, tokenHash []byte, userID string, expires time.Time) error
	atomically(ctx context.Context, f func(tx) error) error
}

type tx interface {
	useReset(tokenHash []byte, now time.Time) (userID string, ok bool, err error)
	setPassword(userID, passwordHash string) (user, error)
	bumpGeneration(userID string) error
	expireOtherResets(userID string, now time.Time) error
	revokeRefreshTokens(userID string, now time.Time) error
	revokeAPIKeys(userID string, now time.Time) (int64, error)
}

type Mailer interface {
	Send(to, subject, body string) error
}
type Pwned interface {
	Count(ctx context.Context, pw string) (int, error)
}
type Limiter interface {
	Allow(ctx context.Context, email, ip string) (bool, error)
}
type Clock interface{ Now() time.Time }

type Feature struct {
	db      store
	mail    Mailer
	pwned   Pwned
	limiter Limiter
	clock   Clock
	appURL  string
	async   func(func())
	hash    func(string) (string, error)
}

// Routes は、この切れの口を mux に登録する
func (f *Feature) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /password-resets", f.request)
	mux.HandleFunc("POST /password-resets/confirm", f.confirm)
}

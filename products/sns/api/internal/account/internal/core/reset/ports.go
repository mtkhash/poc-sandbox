package reset

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound は、Users.ByEmail がその人を見つけられなかったこと
var ErrNotFound = errors.New("not found")

type User struct {
	ID          uuid.UUID
	Name, Email string
}

// Users は、表に対する口。実装は adapter/pg
type Users interface {
	ByEmail(ctx context.Context, email string) (User, error) // いなければ ErrNotFound
	CreateReset(ctx context.Context, tokenHash []byte, userID uuid.UUID, expires time.Time) error
	// Atomically は、f の中の操作を1つのトランザクションにする。f がエラーを返したら、全部なかったことにする
	Atomically(ctx context.Context, f func(Tx) error) error
}

// Tx は、1つのトランザクションの中でできる操作。「どれを・どの順で呼ぶか」は reset.go が決める
type Tx interface {
	// UseReset は、期限内で未使用のトークンを使用済みにして、持ち主を返す。なければ ok=false
	UseReset(tokenHash []byte, now time.Time) (userID uuid.UUID, ok bool, err error)
	SetPassword(userID uuid.UUID, passwordHash string) (User, error)
	BumpGeneration(userID uuid.UUID) error
	ExpireOtherResets(userID uuid.UUID, now time.Time) error
	RevokeRefreshTokens(userID uuid.UUID, now time.Time) error
	RevokeAPIKeys(userID uuid.UUID, now time.Time) (int64, error)
}

type Mailer interface {
	Send(to, subject, body string) error
}

// Pwned は、漏えい済みのパスワードを照らす口（HIBP）。使わない設定なら nil
type Pwned interface {
	Count(ctx context.Context, password string) (int, error)
}

// Passwords は、パスワードのハッシュ。72バイトを超えるなどで作れなければエラー
type Passwords interface {
	Hash(password string) (string, error)
}

// Limiter は、メールを送る回数を数える口。0 なら送ってよい。正ならそれだけ待つ。数える所に届かなければエラー
type Limiter interface {
	Allow(ctx context.Context, email, ip string) (wait time.Duration, err error)
}

type Clock interface{ Now() time.Time }

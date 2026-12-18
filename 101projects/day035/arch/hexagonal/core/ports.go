// Package core は、アプリの中心。HTTP・SQL・SMTP を知らず、必要な外の相手を「ポート」（インターフェース）として自分で宣言する。
package core

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

type User struct{ ID, Name, Email string }

// Users は、外から人を引く口
type Users interface {
	ByEmail(ctx context.Context, email string) (User, error)
	CreateReset(ctx context.Context, tokenHash []byte, userID string, expires time.Time) error
	// Atomically は、f の中の操作を1つのトランザクションにする。f がエラーを返したら全部なかったことにする
	Atomically(ctx context.Context, f func(Tx) error) error
}

// Tx は、1つのトランザクションの中でできる細かい操作。「どれを呼ぶか・どの順か」は core が決める
type Tx interface {
	// UseReset は、期限内で未使用のトークンを使用済みにして、持ち主を返す。なければ ok=false
	UseReset(tokenHash []byte, now time.Time) (userID string, ok bool, err error)
	SetPassword(userID, passwordHash string) (User, error)
	BumpGeneration(userID string) error
	ExpireOtherResets(userID string, now time.Time) error
	RevokeRefreshTokens(userID string, now time.Time) error
	RevokeAPIKeys(userID string, now time.Time) (int64, error)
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

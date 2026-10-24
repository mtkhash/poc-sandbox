// Package repository は、データアクセス層。上（service）から呼ばれ、SQL を知っている。
package repository

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("reset token invalid")
)

type User struct{ ID, Name, Email string }

type UsedReset struct {
	User           User
	RevokedAPIKeys int64
}

type Repository interface {
	UserByEmail(ctx context.Context, email string) (User, error)
	CreateReset(ctx context.Context, tokenHash []byte, userID string, expires time.Time) error
	// UseReset は、1つのトランザクションで、トークンを使用済みにし、パスワードを替え、世代を進め、
	// ほかのリセット・リフレッシュトークン・API キーを止める。決まりの中身は、この中（SQL）にある
	UseReset(ctx context.Context, tokenHash []byte, passwordHash string, now time.Time) (UsedReset, error)
}

package httpenv

import (
	"context"
	"time"

	"sns-api/internal/shared/caller"

	"github.com/google/uuid"
)

// Env は、リクエストから「誰が・どの IP から」を取り出す口。認証は package main のミドルウェアが済ませていて、結果は ctx に入っている。
// 機能の core には、この結果（caller.Caller・viewer の id）だけを渡す
type Env struct {
	Caller   func(context.Context) (caller.Caller, error) // ログインしている人。付いていなければエラー
	Viewer   func(context.Context) *uuid.UUID             // 見ている人。ログインしていなければ nil
	ClientIP func(context.Context) string
	// Deadline は、ログインの印（JWT）の期限（day56 ステップ2）。API キー・ログインしていない時は ok が false
	Deadline func(context.Context) (time.Time, bool)
}

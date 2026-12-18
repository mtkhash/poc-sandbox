// Package relation は、鍵アカウントとフォローの、いつでも正しい決まり（day89 ステップ2）。context も DB も知らない。
// 守ること: 公開アカウントに承認待ちは残らない。フォローする側（core/follow）と鍵を外す側（core/user）が同じ型を使うので、
// 片方だけ直すとビルドが落ちる
package relation

import (
	"errors"

	"github.com/google/uuid"
)

type Status string

const (
	Pending  Status = "pending"
	Accepted Status = "accepted"
)

var ErrSelf = errors.New("cannot follow yourself")

// Account は、フォローされる側の人
type Account struct {
	ID      uuid.UUID
	Private bool
}

// Receive は、from からのフォローをどの状態で受けるか
func (a Account) Receive(from uuid.UUID) (Status, error) {
	if from == a.ID {
		return "", ErrSelf
	}
	if a.Private {
		return Pending, nil
	}
	return Accepted, nil
}

// KeepsPending は、承認待ちを持てるか。持てない（公開）なら、承認待ちは残らず承認済みになる
func (a Account) KeepsPending() bool { return a.Private }

// Package user は、自分（/me）とプロフィールと、部品としての利用者（day25・day25 ステップ4）。day35 で core に移した
package user

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/relation"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("not found")

type Me struct {
	ID          uuid.UUID
	Name        string
	DisplayName string
	Bio         string
	IsPrivate   bool
	CreatedAt   time.Time
}

// Update は、送られた項目だけ（nil は変えない）
type Update struct {
	DisplayName *string
	Bio         *string
	IsPrivate   *bool
}

// Relation は、見ている人とお互いのフォローの状態（none・pending・accepted）
type Relation struct{ Following, FollowedBy string }

type Profile struct {
	Name, DisplayName, Bio                   string
	IsPrivate                                bool
	FollowerCount, FollowingCount, PostCount int
	CanSeePosts                              bool      // 見ている人が投稿を読めるか（見える範囲の決まりは adapter/pg の SQL にある）
	Viewer                                   *Relation // ログインしていない・自分自身なら nil
}

// Part は、部品として返す利用者（BFF が組み立てる）
type Part struct {
	ID                uuid.UUID
	Name, DisplayName string
}

// Users は、表に対する口。実装は adapter/pg
type Users interface {
	Me(ctx context.Context, id uuid.UUID) (Me, error)
	Profile(ctx context.Context, viewer *uuid.UUID, name string) (Profile, error) // いなければ ErrNotFound
	Parts(ctx context.Context, ids []uuid.UUID) ([]Part, error)
	Atomically(ctx context.Context, f func(Tx) error) error
}

type Tx interface {
	// Update は、送られた項目だけを直す。いなければ ErrNotFound
	Update(id uuid.UUID, in Update) (Me, error)
	// AcceptPendingFollowers は、承認待ちのフォローを全部承認する
	AcceptPendingFollowers(id uuid.UUID) error
}

// Notifier は、データが変わった時に、BFF の作り置きを消す知らせの口
type Notifier interface {
	Invalidate(ctx context.Context, users, posts []string)
}

type Service struct {
	Users  Users
	Notify Notifier
}

func (s *Service) Me(ctx context.Context, id uuid.UUID) (Me, error) { return s.Users.Me(ctx, id) }

// Update は、送られた項目だけを直す。鍵を外した時は、承認待ちのフォローを全部承認する（同じトランザクションで）
func (s *Service) Update(ctx context.Context, me caller.Caller, in Update) (Me, error) {
	var u Me
	err := s.Users.Atomically(ctx, func(tx Tx) error {
		var err error
		if u, err = tx.Update(me.ID, in); err != nil {
			return err
		}
		if !(relation.Account{ID: u.ID, Private: u.IsPrivate}).KeepsPending() {
			return tx.AcceptPendingFollowers(me.ID)
		}
		return nil
	})
	if err != nil {
		return Me{}, err
	}
	// 鍵の有無・表示名は、投稿の一覧の見え方にも効く
	s.Notify.Invalidate(ctx, []string{u.Name}, []string{u.Name})
	return u, nil
}

func (s *Service) Profile(ctx context.Context, viewer *uuid.UUID, name string) (Profile, error) {
	return s.Users.Profile(ctx, viewer, name)
}

func (s *Service) Parts(ctx context.Context, ids []uuid.UUID) ([]Part, error) {
	return s.Users.Parts(ctx, ids)
}

// Package follow は、フォローと、鍵アカウントへのフォローの承認（day25）。day35 で core に移した。
// 鍵アカウントへのフォローは承認待ち（pending）から始まり、鍵のないアカウントへは承認済み（accepted）で入る
package follow

import (
	"context"
	"errors"

	"sns-api/internal/shared/caller"

	"github.com/google/uuid"
)

type Status string

const (
	Pending  Status = "pending"
	Accepted Status = "accepted"
)

var (
	ErrNotFound = errors.New("not found")
	ErrSelf     = errors.New("cannot follow yourself")
)

type Summary struct{ Name, DisplayName string }

// Follows は、表に対する口。実装は adapter/pg
type Follows interface {
	UserRef(ctx context.Context, name string) (id uuid.UUID, private bool, err error) // いなければ ErrNotFound
	// Follow は、status で入れる。もうあれば入れず、今の状態を返す
	Follow(ctx context.Context, follower, followee uuid.UUID, status Status) (Status, error)
	Unfollow(ctx context.Context, follower, followee uuid.UUID) error
	Requests(ctx context.Context, me uuid.UUID) ([]Summary, error)
	Approve(ctx context.Context, me uuid.UUID, from string) error // 承認待ちがなければ ErrNotFound
	Reject(ctx context.Context, me uuid.UUID, from string) error  // 同上。断ると行を消す
}

// Notifier は、データが変わった時に、BFF の作り置きを消す知らせの口（ステップ5）
type Notifier interface {
	Invalidate(ctx context.Context, users, posts []string)
}

type Service struct {
	Follows Follows
	Notify  Notifier
}

// Follow は、target をフォローする。鍵アカウントなら承認待ちになる
func (s *Service) Follow(ctx context.Context, me caller.Caller, target string) (Status, error) {
	id, private, err := s.Follows.UserRef(ctx, target)
	if err != nil {
		return "", err
	}
	if id == me.ID {
		return "", ErrSelf
	}
	status := Accepted
	if private {
		status = Pending
	}
	got, err := s.Follows.Follow(ctx, me.ID, id, status)
	if err != nil {
		return "", err
	}
	s.Notify.Invalidate(ctx, []string{me.Name, target}, nil)
	return got, nil
}

func (s *Service) Unfollow(ctx context.Context, me caller.Caller, target string) error {
	id, _, err := s.Follows.UserRef(ctx, target)
	if err != nil {
		return err
	}
	if err := s.Follows.Unfollow(ctx, me.ID, id); err != nil {
		return err
	}
	s.Notify.Invalidate(ctx, []string{me.Name, target}, nil)
	return nil
}

func (s *Service) Requests(ctx context.Context, me caller.Caller) ([]Summary, error) {
	return s.Follows.Requests(ctx, me.ID)
}

// Answer は、from からの承認待ちを承認する（approve）か、断る。承認待ちがなければ ErrNotFound
func (s *Service) Answer(ctx context.Context, me caller.Caller, from string, approve bool) error {
	var err error
	if approve {
		err = s.Follows.Approve(ctx, me.ID, from)
	} else {
		err = s.Follows.Reject(ctx, me.ID, from)
	}
	if err != nil {
		return err
	}
	s.Notify.Invalidate(ctx, []string{me.Name, from}, nil)
	return nil
}

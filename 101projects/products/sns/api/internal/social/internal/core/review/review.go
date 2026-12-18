// Package review は、人の確認（day67 ステップ5）。AI の review・判定し直しをあきらめた unchecked・載せた後に隠した block を、
// 確かめる人が見て、残すか隠すかを決める。誰が確かめてよいかは要求ごとに表を引く（外したら次の要求から効く）
package review

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"sns-api/internal/shared/caller"

	"github.com/google/uuid"
)

var (
	ErrForbidden = errors.New("確かめる人ではありません")
	ErrNotFound  = errors.New("投稿がありません")
)

type Item struct {
	PostID     uuid.UUID
	Author     string
	Body       string
	CreatedAt  time.Time
	Verdict    string
	Categories []string
	Reason     string
	Attempts   int
	Hidden     bool
}

type Store interface {
	IsModerator(ctx context.Context, id uuid.UUID) (bool, error)
	// Queue は、人がまだ決めていない review・試した回数が max に届いた unchecked・block を、古い順に n 件
	Queue(ctx context.Context, n, max int) ([]Item, error)
	// Decide は、隠す・戻すを書き、記録を足す（1つのトランザクション）。書いた人の名前を返す。投稿がなければ ErrNotFound
	Decide(ctx context.Context, moderator, post uuid.UUID, hide bool, note string) (author string, err error)
}

// Notifier は、BFF の作り置きを捨てさせる口（post.Notifier と同じ形）
type Notifier interface {
	Invalidate(ctx context.Context, users, posts []string)
}

type Service struct {
	Store       Store
	Notify      Notifier
	MaxAttempts int // 判定し直しの上限（RECHECK_MAX と同じ）。届いた unchecked だけを人に回す
}

const queueSize = 50

func (s *Service) check(ctx context.Context, me caller.Caller) error {
	ok, err := s.Store.IsModerator(ctx, me.ID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

func (s *Service) Queue(ctx context.Context, me caller.Caller) ([]Item, error) {
	if err := s.check(ctx, me); err != nil {
		return nil, err
	}
	return s.Store.Queue(ctx, queueSize, s.MaxAttempts)
}

// Decide は、残す（hide=false。隠していれば戻す）か隠すかを決める。同じ投稿に2人が決めたら、両方を記録に残し、後の方が効く
func (s *Service) Decide(ctx context.Context, me caller.Caller, post uuid.UUID, hide bool, note string) error {
	if err := s.check(ctx, me); err != nil {
		return err
	}
	author, err := s.Store.Decide(ctx, me.ID, post, hide, note)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "moderation decided", "post_id", post, "moderator", me.Name, "hide", hide)
	s.Notify.Invalidate(ctx, []string{author}, []string{author})
	return nil
}

// Package erase は、退会した人の social の持ち物を消す（day60 ステップ2）。account の消す係が、users の行を消す前に呼ぶ。
// 順は決めて書く: ステップ1で、users を消して CASCADE に任せると、外部キーの引き金の順で post_media → uploads に止められた。
// どの段も「もう無い」を成功とするので、途中で失敗しても、最初からやり直せば同じ結果になる
package erase

import (
	"context"
	"errors"

	"sns-api/internal/social/internal/core/media"

	"github.com/google/uuid"
)

// Store は、social の表への口。実装は adapter/pg
type Store interface {
	// Counterparts は、作り置きを消してもらう相手（フォローの相手・いいねした投稿の書き手）の名前
	Counterparts(ctx context.Context, id uuid.UUID) ([]string, error)
	// DeletePosts は、post_media → posts の順に消す（いいね・判定は posts の CASCADE で消える）
	DeletePosts(ctx context.Context, id uuid.UUID) error
	// DeleteRelations は、その人がしたいいねと、その人のフォロー（する・される）を消す
	DeleteRelations(ctx context.Context, id uuid.UUID) error
	// Uploads は、その人の画像を全部 deleting にして返す（前の回に deleting にした物も入る）
	Uploads(ctx context.Context, id uuid.UUID) ([]media.Record, error)
	// DeleteNoticesBy は、その人が他人に残した知らせ（data の by が名前）を消す。外部キーで辿れないので CASCADE では消えない
	DeleteNoticesBy(ctx context.Context, name string) error
}

// Purger は、画像の1件を、ストレージと表から消す口（media.Service）
type Purger interface {
	Purge(ctx context.Context, r media.Record) error
}

// Notifier は、BFF の作り置きを消す知らせの口
type Notifier interface {
	Invalidate(ctx context.Context, users, posts []string)
}

// ErrLab は、実験用に失敗させた時（LAB_ERASE_FAIL=storage）
var ErrLab = errors.New("実験: ストレージを消す所で失敗させました（LAB_ERASE_FAIL=storage）")

type Service struct {
	Store  Store
	Media  Purger // 画像を使わない設定なら nil（表の行は users の CASCADE で消える）
	Notify Notifier
	// FailStorageOnce は、実験用（day60 ステップ2）。初回（attempt 0）だけ、DB の分を消した後、ストレージを消す所で失敗する
	FailStorageOnce bool
}

func (s *Service) Erase(ctx context.Context, id uuid.UUID, name string, attempt int) error {
	others, err := s.Store.Counterparts(ctx, id)
	if err != nil {
		return err
	}
	if err := s.Store.DeletePosts(ctx, id); err != nil {
		return err
	}
	if err := s.Store.DeleteRelations(ctx, id); err != nil {
		return err
	}
	if s.FailStorageOnce && attempt == 0 {
		return ErrLab
	}
	if s.Media != nil {
		rs, err := s.Store.Uploads(ctx, id)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if err := s.Media.Purge(ctx, r); err != nil {
				return err
			}
		}
	}
	if err := s.Store.DeleteNoticesBy(ctx, name); err != nil {
		return err
	}
	// 作り置きを古い扱いにする。札（sns:tag:…）そのものは消さない: 札は「この時刻より前の作り置きは使えない」という印で、
	// 消すと、まだ残っている古い作り置きが、また使える扱いに戻る
	if s.Notify != nil {
		s.Notify.Invalidate(ctx, append([]string{name}, others...), []string{name})
	}
	return nil
}

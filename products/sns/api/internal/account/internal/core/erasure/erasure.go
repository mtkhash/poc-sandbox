// Package erasure は、退会した人の持ち物を消す係（day60 ステップ2）。退会の受け付け（account.Withdraw）が erasures の表に書いた依頼を、1件ずつ拾う。
// 持ち物は、モジュールごとに持ち主が消す: まず Others（social: 投稿・画像・いいね・フォロー・他人宛ての知らせ）、成功したら Store が
// 自分の持ち物（users の行と、CASCADE で消える認証の表）を消して済みにする。途中で失敗したら、試した回数と理由を残し、次の回に最初からやり直す。
// どの段も「もう無い」を成功として扱うので、何回やり直しても、1回で済んだ時と同じ結果になる
package erasure

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Job は、消す依頼の1件。Attempts は、これまでに試した回数（初回は 0）
type Job struct {
	UserID   uuid.UUID
	Name     string
	Attempts int
}

// Others は、ほかのモジュールの持ち物を消す口（social）。「もう無い」は成功にする
type Others func(ctx context.Context, j Job) error

// Store は、依頼の表への口。実装は adapter/pg
type Store interface {
	// Process は、まだ済んでいない1件を、ほかの台と取り合わずに取り（SKIP LOCKED）、run が成功したら users の行を消して済みにする。
	// run が失敗したら、試した回数と理由を書いて残し、その err を返す。1件もなければ false
	Process(ctx context.Context, run func(context.Context, Job) error) (bool, error)
	// Requeue は、消し終えたはずなのに戻ってきた人（古い dump から戻した時）を、もう一度積む。積んだ人数（day60 ステップ3）
	Requeue(ctx context.Context) (int, error)
}

type Service struct {
	Store  Store
	Others Others
	// Sweep は、ついでに回す掃除（day60 ステップ5: 期限を過ぎた使用済みの nonce・jti）。nil なら回さない。消した行の数を返す
	Sweep func(context.Context) (int64, error)
	kick  chan struct{}
}

func New(store Store, others Others) *Service {
	return &Service{Store: store, Others: others, kick: make(chan struct{}, 1)}
}

// Kick は、退会を受け付けた直後に係を起こす（待たずに消し始める）。起こす知らせが溜まっていれば何もしない
func (s *Service) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Once は、済んでいない依頼を順に片付ける。1件でも失敗したら、その回はそこで止める（同じ依頼をすぐ繰り返さない。次の回にやり直す）。
// ログには名前も id も書かない（ログ・トレースに、消した人の写しを新しく作らない。理由は erasures.last_error に残る）
func (s *Service) Once(ctx context.Context) (done, failed int) {
	start := time.Now()
	if s.Sweep != nil {
		if n, err := s.Sweep(ctx); err != nil {
			slog.WarnContext(ctx, "使用済みの値の掃除に失敗しました", "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "used once swept", "n", n)
		}
	}
	if n, err := s.Store.Requeue(ctx); err != nil {
		slog.WarnContext(ctx, "消し直しの確かめに失敗しました", "err", err)
	} else if n > 0 {
		slog.InfoContext(ctx, "erasure requeued", "n", n, "ms", float64(time.Since(start).Microseconds())/1000)
	}
	for {
		start := time.Now()
		found, err := s.Store.Process(ctx, s.Others)
		if !found {
			if err != nil {
				slog.WarnContext(ctx, "退会の依頼を読めませんでした", "err", err)
			}
			return done, failed
		}
		if err != nil {
			slog.WarnContext(ctx, "erasure failed", "ms", time.Since(start).Milliseconds())
			return done, failed + 1
		}
		slog.InfoContext(ctx, "erasure done", "ms", float64(time.Since(start).Microseconds())/1000)
		done++
	}
}

// Run は、起動の時に1回、その後は every ごとと Kick の時に Once を回す。ctx が終わると止まる
func (s *Service) Run(ctx context.Context, every time.Duration) {
	s.Once(ctx)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.kick:
		}
		s.Once(ctx)
	}
}

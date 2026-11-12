package live

import (
	"context"
	"log/slog"

	"sns-api/internal/social/internal/core/notice"

	"github.com/google/uuid"
)

// Store は、*pg.Notices が満たす
type Store interface {
	Insert(ctx context.Context, to uuid.UUID, ev notice.Event) (int64, error)
}

// Recorder は、表に書いてから Hub に渡す（day56 ステップ2）。書いた番号が SSE の id: になり、張り直した時に、その後の分を表から出し直せる。
// 書けなかった時も、いまつながっている接続には番号なしで渡す（いいね自体は成功させる）
type Recorder struct {
	Store   Store
	Hub     *Hub
	NoTable bool // 実験用（LAB_NOTICE_NOTABLE）。表に書かない
	Bus     *Bus // 台をまたいで配る（day56 ステップ4）。nil ならこの台の Hub だけ
	// LabFallback は実験用（LAB_NOTICE_FALLBACK）。Redis に流せない時、表に書けていても、この台の接続に渡す
	LabFallback bool
}

func (r *Recorder) Publish(ctx context.Context, to uuid.UUID, ev notice.Event) {
	if !r.NoTable {
		id, err := r.Store.Insert(ctx, to, ev)
		if err != nil {
			slog.WarnContext(ctx, "知らせを表に書けませんでした", "type", ev.Type, "err", err)
		}
		ev.ID = id
	}
	if r.Bus != nil {
		err := r.Bus.Publish(ctx, to, ev)
		if err == nil {
			return // 自分の台の接続にも、購読から届く
		}
		slog.WarnContext(ctx, "知らせを Redis に流せませんでした", "type", ev.Type, "err", err)
		// 表に書けていれば、この台の接続にも渡さない（day56 ステップ4）。購読が戻った時に全接続を閉じ、Last-Event-ID で表から出し直す。
		// この台にだけ先に渡すと、受けた接続の Last-Event-ID が、ほかの台で起きた小さい番号を飛び越え、出し直しから漏れた（2台とも3件ずつ欠けた）
		if ev.ID != 0 && !r.LabFallback {
			return
		}
	}
	r.Hub.Publish(ctx, to, ev)
}

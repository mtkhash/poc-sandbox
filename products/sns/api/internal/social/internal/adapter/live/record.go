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
}

func (r *Recorder) Publish(ctx context.Context, to uuid.UUID, ev notice.Event) {
	if !r.NoTable {
		id, err := r.Store.Insert(ctx, to, ev)
		if err != nil {
			slog.WarnContext(ctx, "知らせを表に書けませんでした", "type", ev.Type, "err", err)
		}
		ev.ID = id
	}
	r.Hub.Publish(ctx, to, ev)
}

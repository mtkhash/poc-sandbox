package live

// 台をまたいで知らせを配る（day56 ステップ4）。Go を2台にすると、出来事が起きた台と、宛先の人の接続がある台が違うことがある。
// 表に書いた後に Redis の1つのチャンネルへ PUBLISH し、どの台も（自分も）1本の購読で受けて、自分の Hub に渡す。
// pub/sub は覚えておかない（聞いていない間の分は消える）ので、取りこぼしは表と Last-Event-ID / after の出し直しで埋める

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"sns-api/internal/social/internal/core/notice"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const channel = "sns:notices"

// wire は、チャンネルに流す1件
type wire struct {
	To   uuid.UUID       `json:"to"`
	ID   int64           `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type Bus struct {
	Redis *redis.Client
	Hub   *Hub
	// Resync は、購読が切れて戻った時に、この台の接続をすべて閉じるか。false は実験用（LAB_NOTICE_NORESYNC）
	Resync bool
}

// Publish は、チャンネルに流す。自分の Hub には渡さない（自分も購読で受けるので、渡すと二重になる）
func (b *Bus) Publish(ctx context.Context, to uuid.UUID, ev notice.Event) error {
	data, err := json.Marshal(ev.Data)
	if err != nil {
		return err
	}
	msg, _ := json.Marshal(wire{To: to, ID: ev.ID, Type: ev.Type, Data: data})
	return b.Redis.Publish(ctx, channel, msg).Err()
}

// Run は、購読して、受けた分を Hub に渡す。ctx が取り消されるまで戻らない。
// Channel()（go-redis が中でつなぎ直す）ではなく Receive を回すのは、つなぎ直したこと（2回目の subscribe の確認）を知るため
func (b *Bus) Run(ctx context.Context) {
	ps := b.Redis.Subscribe(ctx, channel)
	defer ps.Close()
	subscribed := false // 1回目の確認の後に来た確認は、つなぎ直し
	down := time.Time{}
	for {
		m, err := ps.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if down.IsZero() {
				down = time.Now()
				slog.Warn("知らせの購読が切れました", "err", err)
			}
			time.Sleep(500 * time.Millisecond) // 次の Receive で go-redis がつなぎ直し、購読し直す
			continue
		}
		switch m := m.(type) {
		case *redis.Subscription:
			if m.Kind != "subscribe" {
				continue
			}
			if subscribed {
				n := 0
				if b.Resync {
					n = b.Hub.CloseAll()
				}
				slog.Warn("知らせの購読がつながり直しました", "downFor", time.Since(down).Round(time.Millisecond).String(), "closed", n, "resync", b.Resync)
			}
			subscribed, down = true, time.Time{}
		case *redis.Message:
			var w wire
			if err := json.Unmarshal([]byte(m.Payload), &w); err != nil {
				slog.Warn("知らせの形が読めません", "err", err)
				continue
			}
			b.Hub.Publish(ctx, w.To, notice.Event{ID: w.ID, Type: w.Type, Data: w.Data})
		}
	}
}

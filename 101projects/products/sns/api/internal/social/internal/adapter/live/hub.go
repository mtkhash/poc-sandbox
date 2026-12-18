// Package live は、知らせを、いまこの台につながっている接続に配る（day56 ステップ1）。
// 利用者ごとに、開いている接続（タブ）の数だけ channel を持つ。この台のメモリだけなので、ほかの台の接続には届かない（ステップ4で Redis を挟む）
package live

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"sns-api/internal/social/internal/core/notice"

	"github.com/google/uuid"
)

// buffer は、1つの接続が読み遅れた時に溜めておける件数。超えたら捨てる（遅い1人のために、書き込みの側を待たせない）
const buffer = 16

type Hub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[chan notice.Event]struct{}
	// closed は、止める途中（day59 ステップ2）。CloseAll の後に来た Subscribe には、閉じた channel を返す
	closed bool
	// Dropped は、溜めきれずに捨てた件数
	Dropped atomic.Int64
}

func NewHub() *Hub { return &Hub{subs: map[uuid.UUID]map[chan notice.Event]struct{}{}} }

// Subscribe は、user 宛ての知らせを受ける channel と、やめる関数を返す
func (h *Hub) Subscribe(user uuid.UUID) (<-chan notice.Event, func()) {
	ch := make(chan notice.Event, buffer)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		close(ch)
		return ch, func() {}
	}
	if h.subs[user] == nil {
		h.subs[user] = map[chan notice.Event]struct{}{}
	}
	h.subs[user][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[user], ch)
		if len(h.subs[user]) == 0 {
			delete(h.subs, user)
		}
		h.mu.Unlock()
	}
}

// Publish は、to の人の、この台にある接続すべてに渡す。待たない
func (h *Hub) Publish(ctx context.Context, to uuid.UUID, ev notice.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[to] {
		select {
		case ch <- ev:
		default:
			h.Dropped.Add(1)
			slog.WarnContext(ctx, "知らせを溜めきれずに捨てました", "type", ev.Type)
		}
	}
}

// CloseAll は、この台の接続をすべて閉じさせる（channel を閉じる。day56 ステップ4）。
// 台をまたぐ知らせの購読が切れていた間の分は、どの接続にも届いていないので、閉じて張り直させ、表から出し直させる
func (h *Hub) CloseAll() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for user, s := range h.subs {
		for ch := range s {
			close(ch)
			n++
		}
		delete(h.subs, user)
	}
	return n
}

// Close は、接続をすべて閉じさせ、この後の Subscribe も閉じた channel にする（day59 ステップ2。台を止める時）。
// 閉じた SSE は、相手が Last-Event-ID 付きで張り直し、ほかの台で表から出し直す
func (h *Hub) Close() int {
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
	return h.CloseAll()
}

// Conns は、いまの接続の数
func (h *Hub) Conns() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, s := range h.subs {
		n += len(s)
	}
	return n
}

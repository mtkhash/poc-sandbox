package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/notice"

	"github.com/coder/websocket"
)

// CloseExpired は、ログインの印の期限で閉じる時の close コード（4000〜4999 はアプリが決めてよい範囲。day56 ステップ3）
const CloseExpired websocket.StatusCode = 4001

// CloseResync は、台をまたぐ知らせの購読が切れて戻った時に閉じる close コード（day56 ステップ4）
const CloseResync websocket.StatusCode = 4002

// wsMessage は、WebSocket で送る1件。SSE の id:・event:・data: を1つの JSON にしたもの。ready は、つないだ時のいまの番号（data なし）
type wsMessage struct {
	ID   int64  `json:"id,omitempty"`
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
}

// ServeWS は、自分宛ての知らせを WebSocket で流す（day56 ステップ3）。誰かは package main が切符で確かめてから渡す。
// after は、最後に受けた番号（クエリの after=）。SSE の Last-Event-ID と同じく、その後の分を先に出し直す。
// 受けるのは制御の枠（pong・close）だけで、ブラウザからのメッセージは読まない（来たら閉じる）
func (h *EventsAPI) ServeWS(w http.ResponseWriter, r *http.Request, me caller.Caller, after *int64, deadline time.Time, origins []string) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// 画面のオリジンだけ。別のサイトのページが、利用者のブラウザから開くのを止める（Cookie を使わないので SameSite は効かない）
		OriginPatterns: origins,
	})
	if err != nil {
		slog.InfoContext(r.Context(), "ws accept", "err", err)
		return // Accept が応答（403 など）を書いている
	}
	defer c.CloseNow()
	// CloseRead は、読む側を引き受け（ping への pong・close の受け答え）、相手が閉じると ctx を取り消す
	ctx := c.CloseRead(r.Context())
	sub, err := h.subscribe(ctx, me.ID, after)
	if err != nil {
		c.Close(websocket.StatusInternalError, "")
		return
	}
	defer sub.cancel()

	var last int64
	send := func(m wsMessage) error {
		b, err := json.Marshal(m)
		if err != nil {
			return err
		}
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return c.Write(wctx, websocket.MessageText, b)
	}
	write := func(ev notice.Event) error {
		if ev.ID != 0 && ev.ID <= last {
			return nil // 出し直しと重なって受け口に来た分
		}
		if ev.ID != 0 {
			last = ev.ID
		}
		return send(wsMessage{ID: ev.ID, Type: ev.Type, Data: ev.Data})
	}
	if sub.cursor > 0 {
		last = sub.cursor
		if err := send(wsMessage{ID: sub.cursor, Type: "ready"}); err != nil {
			return
		}
	}
	for _, ev := range sub.backlog {
		if err := write(ev); err != nil {
			return
		}
	}
	var ping <-chan time.Time
	if h.Ping > 0 {
		t := time.NewTicker(h.Ping)
		defer t.Stop()
		ping = t.C
	}
	var expire <-chan time.Time
	if !deadline.IsZero() {
		t := time.NewTimer(time.Until(deadline))
		defer t.Stop()
		expire = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-expire:
			c.Close(CloseExpired, "token expired") // ブラウザは新しい切符をもらって、after= を付けて開き直す
			return
		case <-ping:
			// ping の枠を送り、pong を待つ（ブラウザは自動で返す）。黙っている接続を中継に切られないため
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := c.Ping(pctx)
			cancel()
			if err != nil && !errors.Is(err, context.Canceled) {
				slog.InfoContext(ctx, "ws ping", "err", err)
				return
			}
		case ev, ok := <-sub.ch:
			if !ok {
				c.Close(CloseResync, "resync") // 台が閉じさせた（day56 ステップ4）。after= を付けて開き直してもらう
				return
			}
			if err := write(ev); err != nil {
				return
			}
		}
	}
}

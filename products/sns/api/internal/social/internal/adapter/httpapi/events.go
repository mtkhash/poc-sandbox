package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"sns-api/internal/shared/httpenv"
	"sns-api/internal/social/internal/core/notice"
	"sns-api/oapi"

	"github.com/google/uuid"
)

// Subscriber は、*live.Hub が満たす
type Subscriber interface {
	Subscribe(user uuid.UUID) (<-chan notice.Event, func())
}

// EventsAPI は、自分宛ての知らせを SSE で流す（day56 ステップ1）
type EventsAPI struct {
	Hub Subscriber
	Env httpenv.Env
}

func (h *EventsAPI) GetEvents(ctx context.Context, _ oapi.GetEventsRequestObject) (oapi.GetEventsResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.GetEvents401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	ch, cancel := h.Hub.Subscribe(me.ID)
	return &stream{ctx: ctx, ch: ch, cancel: cancel}, nil
}

// stream は、生成した GetEvents200TexteventStreamResponse の代わり。生成した方は io.Copy で一度に書くだけで、1件ごとに押し出さない。
// 応答の口（VisitGetEventsResponse）は interface なので、自分で書いた型で満たせる
type stream struct {
	ctx    context.Context // リクエストの ctx。相手が切ると取り消される
	ch     <-chan notice.Event
	cancel func()
}

func (s *stream) VisitGetEventsResponse(w http.ResponseWriter) error {
	defer s.cancel()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	// 間の nginx に溜めさせない（proxy_buffering を、この応答だけ切る）
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w) // 計装などの包みを Unwrap でたどって Flush を呼ぶ
	// 最初に注釈を1行送り、ヘッダーをすぐ相手に届ける（届くまで fetch が返らない）
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return nil
	}
	if err := rc.Flush(); err != nil {
		return err
	}
	for {
		select {
		case <-s.ctx.Done():
			return nil
		case ev := <-s.ch:
			data, err := json.Marshal(ev.Data)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data); err != nil {
				return nil // 相手が切った
			}
			if err := rc.Flush(); err != nil {
				return nil
			}
		}
	}
}

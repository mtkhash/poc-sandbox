package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"sns-api/internal/shared/httpenv"
	"sns-api/internal/social/internal/core/notice"
	"sns-api/oapi"

	"github.com/google/uuid"
)

// Subscriber は、*live.Hub が満たす
type Subscriber interface {
	Subscribe(user uuid.UUID) (<-chan notice.Event, func())
}

// Backlog は、*pg.Notices が満たす。切れていた間の分を出し直す（day56 ステップ2）
type Backlog interface {
	Since(ctx context.Context, user uuid.UUID, after int64, limit int) ([]notice.Event, error)
}

// replayLimit は、張り直しの時に出し直す最大の件数
const replayLimit = 100

// EventsAPI は、自分宛ての知らせを SSE で流す（day56 ステップ1）
type EventsAPI struct {
	Hub     Subscriber
	Backlog Backlog // nil なら出し直さない
	Env     httpenv.Env
	Ping    time.Duration // 黙っている接続を中継に切られないよう、この間隔で注釈を送る（day56 ステップ2）。0 なら送らない
	LabLog  bool          // 実験用（LAB_SSE_LOG）。届いた Last-Event-ID をログに出す
}

func (h *EventsAPI) GetEvents(ctx context.Context, req oapi.GetEventsRequestObject) (oapi.GetEventsResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.GetEvents401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	// 先に受け口を作ってから、表を読む（day56 ステップ2）。逆だと、読んだ後・受け口を作る前に起きた分が、どちらにも入らない
	ch, cancel := h.Hub.Subscribe(me.ID)
	s := &stream{ctx: ctx, ch: ch, cancel: cancel, ping: h.Ping}
	if d, ok := h.Env.Deadline(ctx); ok {
		s.deadline = d
	}
	if h.LabLog {
		slog.InfoContext(ctx, "events open", "user", me.Name, "lastEventId", req.Params.LastEventID)
	}
	if req.Params.LastEventID != nil && h.Backlog != nil {
		if after, err := strconv.ParseInt(*req.Params.LastEventID, 10, 64); err == nil && after >= 0 {
			s.backlog, err = h.Backlog.Since(ctx, me.ID, after, replayLimit)
			if err != nil {
				cancel()
				return nil, err
			}
		}
	}
	return s, nil
}

// stream は、生成した GetEvents200TexteventStreamResponse の代わり。生成した方は io.Copy で一度に書くだけで、1件ごとに押し出さない。
// 応答の口（VisitGetEventsResponse）は interface なので、自分で書いた型で満たせる
type stream struct {
	ctx      context.Context // リクエストの ctx。相手が切ると取り消される
	ch       <-chan notice.Event
	cancel   func()
	backlog  []notice.Event // 張り直しで出し直す分（day56 ステップ2）
	ping     time.Duration
	deadline time.Time // JWT の期限。過ぎたら閉じる（張り直しで、BFF が新しいトークンで開き直す）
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
	var last int64 // 出した最大の番号。出し直しと重なって受け口に来た分を捨てる
	write := func(ev notice.Event) error {
		if ev.ID != 0 && ev.ID <= last {
			return nil
		}
		data, err := json.Marshal(ev.Data)
		if err != nil {
			return err
		}
		if ev.ID != 0 {
			last = ev.ID
			_, err = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, data)
		} else {
			_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data)
		}
		return err
	}
	for _, ev := range s.backlog {
		if err := write(ev); err != nil {
			return nil
		}
	}
	if err := rc.Flush(); err != nil {
		return err
	}
	var ping <-chan time.Time
	if s.ping > 0 {
		t := time.NewTicker(s.ping)
		defer t.Stop()
		ping = t.C
	}
	var expire <-chan time.Time
	if !s.deadline.IsZero() {
		t := time.NewTimer(time.Until(s.deadline))
		defer t.Stop()
		expire = t.C
	}
	for {
		select {
		case <-s.ctx.Done():
			return nil
		case <-expire:
			return nil // 期限で閉じる。EventSource が張り直し、Last-Event-ID で続きを受ける
		case <-ping:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return nil
			}
		case ev := <-s.ch:
			if err := write(ev); err != nil {
				return nil // 相手が切った
			}
		}
		if err := rc.Flush(); err != nil {
			return nil
		}
	}
}

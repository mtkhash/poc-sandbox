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
	Last(ctx context.Context, user uuid.UUID) (int64, error) // いまの最大の番号。なければ 0
}

// subscription は、受け口と、先に出す分（SSE と WebSocket で共有する。day56 ステップ3）
type subscription struct {
	ch      <-chan notice.Event
	cancel  func()
	backlog []notice.Event // 張り直しで出し直す分
	cursor  int64          // after がない接続に、いまの最大の番号を渡す（day56 ステップ3）。0 なら渡さない
}

// subscribe は、先に受け口を作ってから、表を読む（day56 ステップ2）。逆だと、読んだ後・受け口を作る前に起きた分が、どちらにも入らない。
// after がない（まだ1件も受けていない）接続には、いまの最大の番号を返す。番号を持たないまま切れると、張り直しで出し直す起点がないため（day56 ステップ3）
func (h *EventsAPI) subscribe(ctx context.Context, user uuid.UUID, after *int64) (*subscription, error) {
	ch, cancel := h.Hub.Subscribe(user)
	sub := &subscription{ch: ch, cancel: cancel}
	if h.Backlog == nil {
		return sub, nil
	}
	var err error
	if after != nil {
		sub.backlog, err = h.Backlog.Since(ctx, user, *after, replayLimit)
	} else {
		sub.cursor, err = h.Backlog.Last(ctx, user)
	}
	if err != nil {
		cancel()
		return nil, err
	}
	return sub, nil
}

func parseAfter(raw *string) *int64 {
	if raw == nil {
		return nil
	}
	n, err := strconv.ParseInt(*raw, 10, 64)
	if err != nil || n < 0 {
		return nil
	}
	return &n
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
	sub, err := h.subscribe(ctx, me.ID, parseAfter(req.Params.LastEventID))
	if err != nil {
		return nil, err
	}
	s := &stream{ctx: ctx, subscription: sub, ping: h.Ping}
	if h.LabLog {
		// この台の接続の数も出す（day56 ステップ6。代表のタブだけが開いているかを数える）
		conns := func() int {
			if c, ok := h.Hub.(interface{ Conns() int }); ok {
				return c.Conns()
			}
			return -1
		}
		slog.InfoContext(ctx, "events open", "user", me.Name, "lastEventId", req.Params.LastEventID, "conns", conns())
		s.labClosed = func() { slog.Info("events close", "user", me.Name, "conns", conns()) }
	}
	if d, ok := h.Env.Deadline(ctx); ok {
		s.deadline = d
	}
	return s, nil
}

// stream は、生成した GetEvents200TexteventStreamResponse の代わり。生成した方は io.Copy で一度に書くだけで、1件ごとに押し出さない。
// 応答の口（VisitGetEventsResponse）は interface なので、自分で書いた型で満たせる
type stream struct {
	ctx context.Context // リクエストの ctx。相手が切ると取り消される
	*subscription
	ping      time.Duration
	deadline  time.Time // JWT の期限。過ぎたら閉じる（張り直しで、BFF が新しいトークンで開き直す）
	labClosed func()    // 実験用（LAB_SSE_LOG）。閉じた後の接続の数をログに出す
}

func (s *stream) VisitGetEventsResponse(w http.ResponseWriter) error {
	defer func() {
		s.cancel()
		if s.labClosed != nil {
			s.labClosed()
		}
	}()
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
	// いまの番号を渡す件（day56 ステップ3）。EventSource はこれで last event ID を持つ。
	// 番号だけ（event・data なし）だと、ブラウザは件を配らないので JS から番号を読めず、代表のタブを替える時（ステップ6）に引き継げなかった。
	// そこで event: ready と空の data を付けて配らせる（ready を聞いていない画面には何も起きない）
	if s.cursor > 0 {
		last = s.cursor
		if _, err := fmt.Fprintf(w, "id: %d\nevent: ready\ndata: {}\n\n", s.cursor); err != nil {
			return nil
		}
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
		case ev, ok := <-s.ch:
			if !ok {
				return nil // 台が閉じさせた（day56 ステップ4）。EventSource が張り直し、Last-Event-ID で続きを受ける
			}
			if err := write(ev); err != nil {
				return nil // 相手が切った
			}
		}
		if err := rc.Flush(); err != nil {
			return nil
		}
	}
}

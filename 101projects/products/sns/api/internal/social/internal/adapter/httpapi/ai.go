package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sns-api/internal/shared/httpenv"

	"sns-api/internal/social/internal/core/ai"
	"sns-api/oapi"
)

// AIAPI は、AI の2つの操作（判定・タイムラインの要約。day28）
type AIAPI struct {
	Core *ai.Service
	Env  httpenv.Env
}

func aiUnavailable(detail string) oapi.AIUnavailableApplicationProblemPlusJSONResponse {
	return oapi.AIUnavailableApplicationProblemPlusJSONResponse(problem(503, "Service Unavailable", detail))
}

func (h *AIAPI) SummarizeTimeline(ctx context.Context, req oapi.SummarizeTimelineRequestObject) (oapi.SummarizeTimelineResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.SummarizeTimeline401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	question := ""
	if req.Body.Question != nil {
		question = *req.Body.Question
	}
	sum, err := h.Core.Summarize(ctx, me.ID, question)
	switch {
	case errors.Is(err, ai.ErrDisabled):
		return oapi.SummarizeTimeline503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("AI の機能は使えません")}, nil
	case errors.Is(err, ai.ErrUnavailable):
		return oapi.SummarizeTimeline503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("いま要約できません。時間をおいてやり直してください")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.SummarizeTimeline200JSONResponse(oapi.TimelineSummary{Summary: sum.Text, PostIds: sum.PostIDs}), nil
}

func (h *AIAPI) Moderate(ctx context.Context, req oapi.ModerateRequestObject) (oapi.ModerateResponseObject, error) {
	m, err := h.Core.Moderate(ctx, req.Body.Body)
	if errors.Is(err, ai.ErrDisabled) {
		return oapi.Moderate503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("AI の機能は使えません")}, nil
	}
	if err != nil {
		return oapi.Moderate503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("いま判定できません。時間をおいてやり直してください")}, nil
	}
	cats := make([]oapi.ModerationCategories, len(m.Categories))
	for i, c := range m.Categories {
		cats[i] = oapi.ModerationCategories(c)
	}
	return oapi.Moderate200JSONResponse(oapi.Moderation{Verdict: oapi.ModerationVerdict(m.Verdict), Categories: cats, Reason: m.Reason}), nil
}

// StreamTimelineSummary は、要約をできた所から SSE で返す（day67 ステップ2）。
// 使えない設定（キーがない）は、流し始める前に 503 にする。流し始めた後に要約できなくなったら、event: error で知らせる
func (h *AIAPI) StreamTimelineSummary(ctx context.Context, req oapi.StreamTimelineSummaryRequestObject) (oapi.StreamTimelineSummaryResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.StreamTimelineSummary401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	if !h.Core.Enabled() {
		return oapi.StreamTimelineSummary503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("AI の機能は使えません")}, nil
	}
	question := ""
	if req.Body.Question != nil {
		question = *req.Body.Question
	}
	return &summaryStream{ctx: ctx, run: func(ctx context.Context, onText ai.TextFunc) (ai.Summary, error) {
		return h.Core.SummarizeStream(ctx, me.ID, question, onText)
	}}, nil
}

// summaryStream は、生成した 200 の型（io.Copy で一度に書くだけ）の代わり。events.go の stream と同じ形
type summaryStream struct {
	ctx context.Context
	run func(ctx context.Context, onText ai.TextFunc) (ai.Summary, error)
}

func (s *summaryStream) VisitStreamTimelineSummaryResponse(w http.ResponseWriter) error {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no") // 間の nginx に溜めさせない
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	send := func(event string, data any) {
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		_ = rc.Flush() // 1件ごとに押し出す。相手が切っていれば ctx が取り消され、Claude への接続も閉じる
	}
	// ヘッダーをすぐ届ける（届くまで fetch が返らない）
	fmt.Fprint(w, ": started\n\n")
	_ = rc.Flush()
	sum, err := s.run(s.ctx, func(text string) { send("delta", map[string]string{"text": text}) })
	if err != nil {
		detail := "いま要約できません。時間をおいてやり直してください"
		if !errors.Is(err, ai.ErrUnavailable) {
			slog.ErrorContext(s.ctx, "summary stream", "err", err)
			detail = "要約の途中で失敗しました"
		}
		send("error", map[string]string{"detail": detail})
		return nil
	}
	send("done", oapi.TimelineSummary{Summary: sum.Text, PostIds: sum.PostIDs})
	return nil
}

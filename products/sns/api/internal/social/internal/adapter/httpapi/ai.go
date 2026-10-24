package httpapi

import (
	"context"
	"errors"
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

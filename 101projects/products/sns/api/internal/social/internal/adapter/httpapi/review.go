package httpapi

import (
	"context"
	"errors"

	"sns-api/internal/shared/httpenv"
	"sns-api/internal/social/internal/core/review"
	"sns-api/oapi"
)

// ReviewAPI は、人の確認の2つの操作（day67 ステップ5）
type ReviewAPI struct {
	Core *review.Service
	Env  httpenv.Env
}

func forbiddenReview() oapi.ForbiddenApplicationProblemPlusJSONResponse {
	return oapi.ForbiddenApplicationProblemPlusJSONResponse(problem(403, "Forbidden", review.ErrForbidden.Error()))
}

func (h *ReviewAPI) GetModerationQueue(ctx context.Context, _ oapi.GetModerationQueueRequestObject) (oapi.GetModerationQueueResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.GetModerationQueue401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	items, err := h.Core.Queue(ctx, me)
	if errors.Is(err, review.ErrForbidden) {
		return oapi.GetModerationQueue403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbiddenReview()}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(oapi.GetModerationQueue200JSONResponse, len(items))
	for i, it := range items {
		out[i] = oapi.ModerationItem{PostId: it.PostID, Author: it.Author, Body: it.Body, CreatedAt: it.CreatedAt, Verdict: oapi.ModerationItemVerdict(it.Verdict),
			Categories: it.Categories, Reason: it.Reason, Attempts: it.Attempts, Hidden: it.Hidden}
	}
	return out, nil
}

func (h *ReviewAPI) DecideModeration(ctx context.Context, req oapi.DecideModerationRequestObject) (oapi.DecideModerationResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.DecideModeration401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	note := ""
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	err = h.Core.Decide(ctx, me, req.PostId, req.Body.Action == oapi.Hide, note)
	switch {
	case errors.Is(err, review.ErrForbidden):
		return oapi.DecideModeration403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbiddenReview()}, nil
	case errors.Is(err, review.ErrNotFound):
		return oapi.DecideModeration404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return oapi.DecideModeration204Response{}, nil
}

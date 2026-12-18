package httpapi

import (
	"context"
	"errors"
	"sns-api/internal/shared/httpenv"

	"sns-api/internal/social/internal/core/follow"
	"sns-api/internal/social/internal/core/relation"
	"sns-api/oapi"
)

// FollowAPI は、フォローと承認の5つの操作
type FollowAPI struct {
	Core *follow.Service
	Env  httpenv.Env
}

func (h *FollowAPI) Follow(ctx context.Context, req oapi.FollowRequestObject) (oapi.FollowResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.Follow401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	st, err := h.Core.Follow(ctx, me, req.Name)
	switch {
	case errors.Is(err, follow.ErrNotFound):
		return oapi.Follow404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	case errors.Is(err, relation.ErrSelf):
		return oapi.Follow400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("name", "自分はフォローできません")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.Follow200JSONResponse{Status: oapi.FollowStatus(st)}, nil
}

func (h *FollowAPI) Unfollow(ctx context.Context, req oapi.UnfollowRequestObject) (oapi.UnfollowResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.Unfollow401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = h.Core.Unfollow(ctx, me, req.Name)
	if errors.Is(err, follow.ErrNotFound) {
		return oapi.Unfollow404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.Unfollow204Response{}, nil
}

func (h *FollowAPI) ListFollowRequests(ctx context.Context, _ oapi.ListFollowRequestsRequestObject) (oapi.ListFollowRequestsResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.ListFollowRequests401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	list, err := h.Core.Requests(ctx, me)
	if err != nil {
		return nil, err
	}
	out := make([]oapi.UserSummary, 0, len(list))
	for _, u := range list {
		out = append(out, oapi.UserSummary{Name: u.Name, DisplayName: u.DisplayName})
	}
	return oapi.ListFollowRequests200JSONResponse(out), nil
}

func (h *FollowAPI) ApproveFollowRequest(ctx context.Context, req oapi.ApproveFollowRequestRequestObject) (oapi.ApproveFollowRequestResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.ApproveFollowRequest401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = h.Core.Answer(ctx, me, req.Name, true)
	if errors.Is(err, follow.ErrNotFound) {
		return oapi.ApproveFollowRequest404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その人からの承認待ちはありません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.ApproveFollowRequest204Response{}, nil
}

func (h *FollowAPI) RejectFollowRequest(ctx context.Context, req oapi.RejectFollowRequestRequestObject) (oapi.RejectFollowRequestResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.RejectFollowRequest401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = h.Core.Answer(ctx, me, req.Name, false)
	if errors.Is(err, follow.ErrNotFound) {
		return oapi.RejectFollowRequest404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その人からの承認待ちはありません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.RejectFollowRequest204Response{}, nil
}

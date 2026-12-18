package httpapi

import (
	"context"
	"errors"
	"sns-api/internal/shared/httpenv"

	"sns-api/internal/social/internal/core/user"
	"sns-api/oapi"

	"github.com/google/uuid"
)

// UserAPI は、自分・プロフィール・部品としての利用者の操作
type UserAPI struct {
	Core *user.Service
	Env  httpenv.Env
}

func me(u user.Me) oapi.Me {
	return oapi.Me{Id: u.ID, Name: u.Name, DisplayName: u.DisplayName, Bio: u.Bio, IsPrivate: u.IsPrivate, CreatedAt: u.CreatedAt}
}

func (h *UserAPI) GetMe(ctx context.Context, _ oapi.GetMeRequestObject) (oapi.GetMeResponseObject, error) {
	who, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.GetMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	u, err := h.Core.Me(ctx, who.ID)
	if errors.Is(err, user.ErrNotFound) {
		return oapi.GetMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("利用者がいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.GetMe200JSONResponse(me(u)), nil
}

func (h *UserAPI) UpdateMe(ctx context.Context, req oapi.UpdateMeRequestObject) (oapi.UpdateMeResponseObject, error) {
	who, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.UpdateMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	u, err := h.Core.Update(ctx, who, user.Update{DisplayName: req.Body.DisplayName, Bio: req.Body.Bio, IsPrivate: req.Body.IsPrivate})
	if errors.Is(err, user.ErrNotFound) {
		return oapi.UpdateMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("利用者がいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.UpdateMe200JSONResponse(me(u)), nil
}

func (h *UserAPI) GetProfile(ctx context.Context, req oapi.GetProfileRequestObject) (oapi.GetProfileResponseObject, error) {
	p, err := h.Core.Profile(ctx, h.Env.Viewer(ctx), req.Name)
	if errors.Is(err, user.ErrNotFound) {
		return oapi.GetProfile404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	out := oapi.Profile{Name: p.Name, DisplayName: p.DisplayName, Bio: p.Bio, IsPrivate: p.IsPrivate,
		FollowerCount: p.FollowerCount, FollowingCount: p.FollowingCount, PostCount: p.PostCount, CanSeePosts: p.CanSeePosts}
	if p.Viewer != nil {
		out.Viewer = &oapi.ViewerRelation{Following: oapi.FollowStatus(p.Viewer.Following), FollowedBy: oapi.FollowStatus(p.Viewer.FollowedBy)}
	}
	return oapi.GetProfile200JSONResponse(out), nil
}

func (h *UserAPI) GetUserPart(ctx context.Context, req oapi.GetUserPartRequestObject) (oapi.GetUserPartResponseObject, error) {
	parts, err := h.Core.Parts(ctx, []uuid.UUID{req.UserId})
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return oapi.GetUserPart404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	return oapi.GetUserPart200JSONResponse(userPart(parts[0])), nil
}

func (h *UserAPI) ListUserParts(ctx context.Context, req oapi.ListUserPartsRequestObject) (oapi.ListUserPartsResponseObject, error) {
	parts, err := h.Core.Parts(ctx, req.Params.Ids)
	if err != nil {
		return nil, err
	}
	out := make([]oapi.UserPart, 0, len(parts))
	for _, p := range parts {
		out = append(out, userPart(p))
	}
	return oapi.ListUserParts200JSONResponse(out), nil
}

func userPart(p user.Part) oapi.UserPart {
	return oapi.UserPart{Id: p.ID, Name: p.Name, DisplayName: p.DisplayName}
}

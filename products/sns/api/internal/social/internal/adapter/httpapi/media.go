package httpapi

import (
	"context"
	"errors"

	"sns-api/internal/shared/httpenv"
	"sns-api/internal/social/internal/core/media"
	"sns-api/oapi"
)

// MediaAPI は、画像を置くための操作（day55）。Core が nil なら、ストレージを使わない設定
type MediaAPI struct {
	Core *media.Service
	Env  httpenv.Env
}

var errNoStorage = errors.New("STORAGE_ENDPOINT が空なので、画像は使えません")

func (h *MediaAPI) CreateUpload(ctx context.Context, req oapi.CreateUploadRequestObject) (oapi.CreateUploadResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.CreateUpload401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	if h.Core == nil {
		return nil, errNoStorage
	}
	u, err := h.Core.NewUpload(ctx, me, string(req.Body.ContentType), req.Body.Size)
	switch {
	case errors.Is(err, media.ErrType):
		return oapi.CreateUpload400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("contentType", "受け付けない種類です")}, nil
	case errors.Is(err, media.ErrTooLarge):
		return oapi.CreateUpload413ApplicationProblemPlusJSONResponse(problem(413, "Content Too Large", "画像が大きすぎます")), nil
	case err != nil:
		return nil, err
	}
	signed := func(s media.Signed) oapi.SignedRequest {
		r := oapi.SignedRequest{Url: s.URL}
		if s.Headers != nil {
			r.Headers = &s.Headers
		}
		if s.Fields != nil {
			r.Fields = &s.Fields
		}
		return r
	}
	return oapi.CreateUpload201JSONResponse{Id: u.ID, Key: u.Key, ExpiresAt: u.ExpiresAt, Put: signed(u.Put), Post: signed(u.Post)}, nil
}

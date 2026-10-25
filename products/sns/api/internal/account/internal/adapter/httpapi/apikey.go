package httpapi

import (
	"context"
	"errors"
	"sns-api/internal/shared/httpenv"

	"sns-api/internal/account/internal/core/apikey"
	"sns-api/oapi"
)

// APIKeyAPI は、API キーの3つの操作（本人の JWT だけ。仕様の security で API キーを断る）
type APIKeyAPI struct {
	Core *apikey.Service
	Env  httpenv.Env
}

func toAPIKey(k apikey.Key) oapi.ApiKey {
	scopes := make([]oapi.ApiKeyScope, 0, len(k.Scopes))
	for _, s := range k.Scopes {
		scopes = append(scopes, oapi.ApiKeyScope(s))
	}
	if len(scopes) == 0 {
		scopes = nil
	}
	return oapi.ApiKey{Id: k.ID, Name: k.Name, Prefix: k.Prefix, Scopes: scopes, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt, RevokedAt: k.RevokedAt}
}

func (h *APIKeyAPI) ListApiKeys(ctx context.Context, _ oapi.ListApiKeysRequestObject) (oapi.ListApiKeysResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.ListApiKeys401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	keys, err := h.Core.List(ctx, me)
	if err != nil {
		return nil, err
	}
	out := make([]oapi.ApiKey, 0, len(keys))
	for _, k := range keys {
		out = append(out, toAPIKey(k))
	}
	return oapi.ListApiKeys200JSONResponse(out), nil
}

func (h *APIKeyAPI) CreateApiKey(ctx context.Context, req oapi.CreateApiKeyRequestObject) (oapi.CreateApiKeyResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.CreateApiKey401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	var scopes []string
	for _, sc := range req.Body.Scopes {
		scopes = append(scopes, string(sc))
	}
	k, secret, err := h.Core.Create(ctx, me, req.Body.Name, scopes)
	if err != nil {
		return nil, err
	}
	a := toAPIKey(k)
	return oapi.CreateApiKey201JSONResponse{
		Id: a.Id, Name: a.Name, Prefix: a.Prefix, Scopes: a.Scopes, CreatedAt: a.CreatedAt,
		LastUsedAt: a.LastUsedAt, RevokedAt: a.RevokedAt, Key: secret,
	}, nil
}

func (h *APIKeyAPI) RevokeApiKey(ctx context.Context, req oapi.RevokeApiKeyRequestObject) (oapi.RevokeApiKeyResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.RevokeApiKey401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = h.Core.Revoke(ctx, me, req.KeyId)
	if errors.Is(err, apikey.ErrNotFound) {
		return oapi.RevokeApiKey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その API キーはありません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.RevokeApiKey204Response{}, nil
}

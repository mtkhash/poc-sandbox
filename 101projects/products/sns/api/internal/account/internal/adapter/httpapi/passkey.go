package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"

	"sns-api/internal/account/internal/core/passkey"
	"sns-api/oapi"
)

// PasskeyAPI は、パスキーの操作（day38 ステップ5）。Core が nil（WEBAUTHN_* がない）なら 404
type PasskeyAPI struct {
	Core     *passkey.Service
	Caller   func(context.Context) (passkey.User, error)
	ClientIP func(context.Context) string
}

func (h *PasskeyAPI) off() bool { return h.Core == nil }

func challenge(id [16]byte, options []byte) (oapi.PasskeyChallenge, error) {
	var o map[string]any
	if err := json.Unmarshal(options, &o); err != nil {
		return oapi.PasskeyChallenge{}, err
	}
	return oapi.PasskeyChallenge{ChallengeId: id, Options: o}, nil
}

func toPasskey(p passkey.Passkey) oapi.Passkey {
	return oapi.Passkey{Id: passkey.EncodeID(p.ID), Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt}
}

func (h *PasskeyAPI) ListMyPasskeys(ctx context.Context, _ oapi.ListMyPasskeysRequestObject) (oapi.ListMyPasskeysResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.off() {
		return oapi.ListMyPasskeys404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーは、このサーバーでは設定されていません")}, nil
	}
	list, err := h.Core.List(ctx, who.ID)
	if err != nil {
		return nil, err
	}
	out := oapi.ListMyPasskeys200JSONResponse{Passkeys: []oapi.Passkey{}}
	for _, p := range list {
		out.Passkeys = append(out.Passkeys, toPasskey(p))
	}
	return out, nil
}

func (h *PasskeyAPI) BeginMyPasskey(ctx context.Context, req oapi.BeginMyPasskeyRequestObject) (oapi.BeginMyPasskeyResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.off() {
		return oapi.BeginMyPasskey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーは、このサーバーでは設定されていません")}, nil
	}
	id, opts, err := h.Core.Begin(ctx, who, req.Body.Password, h.ClientIP(ctx))
	var many *passkey.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.BeginMyPasskey429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, passkey.ErrNoPassword):
		return oapi.BeginMyPasskey403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden(noPassword)}, nil
	case errors.Is(err, passkey.ErrWrongPassword):
		return oapi.BeginMyPasskey403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスワードが違います")}, nil
	case errors.Is(err, passkey.ErrLimit):
		return oapi.BeginMyPasskey403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスキーは 10 個までです。使っていないものを消してください")}, nil
	case err != nil:
		return nil, err
	}
	c, err := challenge(id, opts)
	return oapi.BeginMyPasskey200JSONResponse(c), err
}

func (h *PasskeyAPI) FinishMyPasskey(ctx context.Context, req oapi.FinishMyPasskeyRequestObject) (oapi.FinishMyPasskeyResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.off() {
		return oapi.FinishMyPasskey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーは、このサーバーでは設定されていません")}, nil
	}
	raw, err := json.Marshal(req.Body.Credential)
	if err != nil {
		return nil, err
	}
	p, err := h.Core.Finish(ctx, who, req.Body.ChallengeId, raw, req.Body.Name)
	switch {
	case errors.Is(err, passkey.ErrChallenge):
		return oapi.FinishMyPasskey400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("challengeId", "登録の途中の情報が見つからないか、時間が切れました。はじめからやり直してください")}, nil
	case errors.Is(err, passkey.ErrFailed):
		return oapi.FinishMyPasskey400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("credential", "端末が作った資格情報を確かめられませんでした")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.FinishMyPasskey201JSONResponse(toPasskey(p)), nil
}

func (h *PasskeyAPI) DeleteMyPasskey(ctx context.Context, req oapi.DeleteMyPasskeyRequestObject) (oapi.DeleteMyPasskeyResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.off() {
		return oapi.DeleteMyPasskey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーは、このサーバーでは設定されていません")}, nil
	}
	credID, err := base64.RawURLEncoding.DecodeString(req.Id)
	if err != nil {
		return oapi.DeleteMyPasskey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーが見つかりません")}, nil
	}
	err = h.Core.Remove(ctx, who, credID, req.Body.Password, h.ClientIP(ctx))
	var many *passkey.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.DeleteMyPasskey429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, passkey.ErrNoPassword):
		return oapi.DeleteMyPasskey403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden(noPassword)}, nil
	case errors.Is(err, passkey.ErrWrongPassword):
		return oapi.DeleteMyPasskey403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスワードが違います")}, nil
	case errors.Is(err, passkey.ErrNotFound):
		return oapi.DeleteMyPasskey404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーが見つかりません")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.DeleteMyPasskey204Response{}, nil
}

func (h *PasskeyAPI) BeginPasskeyLogin(ctx context.Context, _ oapi.BeginPasskeyLoginRequestObject) (oapi.BeginPasskeyLoginResponseObject, error) {
	if h.off() {
		return oapi.BeginPasskeyLogin404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーは、このサーバーでは設定されていません")}, nil
	}
	id, opts, err := h.Core.LoginBegin(ctx, h.ClientIP(ctx))
	var many *passkey.TooManyError
	if errors.As(err, &many) {
		return oapi.BeginPasskeyLogin429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	}
	if err != nil {
		return nil, err
	}
	c, err := challenge(id, opts)
	return oapi.BeginPasskeyLogin200JSONResponse(c), err
}

func (h *PasskeyAPI) FinishPasskeyLogin(ctx context.Context, req oapi.FinishPasskeyLoginRequestObject) (oapi.FinishPasskeyLoginResponseObject, error) {
	if h.off() {
		return oapi.FinishPasskeyLogin404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("パスキーは、このサーバーでは設定されていません")}, nil
	}
	raw, err := json.Marshal(req.Body.Credential)
	if err != nil {
		return nil, err
	}
	t, err := h.Core.LoginFinish(ctx, req.Body.ChallengeId, raw, h.ClientIP(ctx))
	var many *passkey.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.FinishPasskeyLogin429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, passkey.ErrChallenge), errors.Is(err, passkey.ErrFailed), errors.Is(err, passkey.ErrCloned):
		// 理由は分けて言わない（ログには残る）
		return oapi.FinishPasskeyLogin401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("パスキーでログインできませんでした。もう一度試すか、パスワードでログインしてください")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.FinishPasskeyLogin200JSONResponse(oapi.TokenPair{AccessToken: t.Access, RefreshToken: t.Refresh, TokenType: oapi.Bearer, ExpiresIn: t.ExpiresIn, DeviceToken: t.Device}), nil
}

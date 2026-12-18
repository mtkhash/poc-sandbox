package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math"

	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/mfa"
	"sns-api/oapi"
)

// MFAAPI は、2 段階認証の操作（day38）。Core が nil（TOTP_KEY を置いていない）なら、設定の操作は 404、ログインの 2 段目は切符が使えない
type MFAAPI struct {
	Core     *mfa.Service
	Login    *account.Service
	Caller   func(context.Context) (mfa.User, error)
	ClientIP func(context.Context) string
}

func tooMany(wait interface{ Seconds() float64 }) oapi.LoginTooManyRequestsApplicationProblemPlusJSONResponse {
	secs := int(math.Ceil(wait.Seconds()))
	return oapi.LoginTooManyRequestsApplicationProblemPlusJSONResponse{
		Body:    problem(429, "Too Many Requests", fmt.Sprintf("試行が多すぎます。%d 秒待ってください", secs)),
		Headers: oapi.LoginTooManyRequestsResponseHeaders{RetryAfter: &secs},
	}
}

const noPassword = "パスワードのないアカウント（Google だけで登録）では、まだ設定できません。Google 側の 2 段階認証を使ってください"

const notConfigured = "2 段階認証は、このサーバーでは設定されていません"

func (h *MFAAPI) CreateTokenMfa(ctx context.Context, req oapi.CreateTokenMfaRequestObject) (oapi.CreateTokenMfaResponseObject, error) {
	pair, err := h.Login.LoginMFA(ctx, req.Body.MfaToken, req.Body.Code, h.ClientIP(ctx))
	var many *account.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.CreateTokenMfa429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, account.ErrTicketInvalid):
		return oapi.CreateTokenMfa401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("確認の時間が切れました。パスワードからやり直してください")}, nil
	case errors.Is(err, account.ErrBadCode):
		return oapi.CreateTokenMfa401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("コードが違います")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.CreateTokenMfa200JSONResponse(toTokenPair(pair)), nil
}

func (h *MFAAPI) GetMyTotp(ctx context.Context, _ oapi.GetMyTotpRequestObject) (oapi.GetMyTotpResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.Core == nil {
		return oapi.GetMyTotp404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound(notConfigured)}, nil
	}
	on, err := h.Core.Enabled(ctx, who.ID)
	if err != nil {
		return nil, err
	}
	left, err := h.Core.Left(ctx, who.ID)
	if err != nil {
		return nil, err
	}
	return oapi.GetMyTotp200JSONResponse{Enabled: on, RecoveryCodesLeft: left}, nil
}

func (h *MFAAPI) StartMyTotp(ctx context.Context, req oapi.StartMyTotpRequestObject) (oapi.StartMyTotpResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.Core == nil {
		return oapi.StartMyTotp404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound(notConfigured)}, nil
	}
	su, err := h.Core.Start(ctx, who, req.Body.Password, h.ClientIP(ctx))
	var many *mfa.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.StartMyTotp429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, mfa.ErrNoPassword):
		return oapi.StartMyTotp403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden(noPassword)}, nil
	case errors.Is(err, mfa.ErrWrongPassword):
		return oapi.StartMyTotp403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスワードが違います")}, nil
	case errors.Is(err, mfa.ErrAlreadyEnabled):
		return oapi.StartMyTotp409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("2 段階認証はもう有効です。作り直すには、いったん外してください")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.StartMyTotp200JSONResponse{Secret: su.Secret, OtpauthUrl: su.URL}, nil
}

func (h *MFAAPI) ConfirmMyTotp(ctx context.Context, req oapi.ConfirmMyTotpRequestObject) (oapi.ConfirmMyTotpResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.Core == nil {
		return oapi.ConfirmMyTotp404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound(notConfigured)}, nil
	}
	codes, err := h.Core.Enable(ctx, who, req.Body.Code, h.ClientIP(ctx))
	var many *mfa.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.ConfirmMyTotp429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, mfa.ErrBadCode), errors.Is(err, mfa.ErrNoSetup):
		// 401 だと BFF はアクセストークンが切れたと読む。コードの間違いは 400
		return oapi.ConfirmMyTotp400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("code", "コードが違います。認証アプリに出ている 6 桁を、30 秒以内に入れてください")}, nil
	case errors.Is(err, mfa.ErrAlreadyEnabled):
		return oapi.ConfirmMyTotp409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("2 段階認証はもう有効です")}, nil
	case err != nil:
		return nil, err
	}
	// 有効にした時に、ほかのログインと一緒に、この画面の組も止めた（day60 ステップ6）。この画面には新しい鎖の組を渡し、
	// BFF がセッションに書き直す。Go は JWT から「どの鎖か」が分からないので、自分の鎖だけ残す形にはしない。
	// ここで失敗すると、有効にはなったがこの画面もログアウトになる（パスワードと2段目でログインし直せる）
	pair, err := h.Login.Session(ctx, account.User{ID: who.ID, Name: who.Name})
	if err != nil {
		return nil, err
	}
	return oapi.ConfirmMyTotp200JSONResponse{RecoveryCodes: codes, Session: toTokenPair(pair)}, nil
}

func (h *MFAAPI) DisableMyTotp(ctx context.Context, req oapi.DisableMyTotpRequestObject) (oapi.DisableMyTotpResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if h.Core == nil {
		return oapi.DisableMyTotp404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound(notConfigured)}, nil
	}
	err = h.Core.Remove(ctx, who, req.Body.Password, req.Body.Code, h.ClientIP(ctx))
	var many *mfa.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.DisableMyTotp429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, mfa.ErrNoPassword):
		return oapi.DisableMyTotp403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden(noPassword)}, nil
	case errors.Is(err, mfa.ErrWrongPassword):
		return oapi.DisableMyTotp403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスワードが違います")}, nil
	case errors.Is(err, mfa.ErrBadCode):
		return oapi.DisableMyTotp403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("コードが違います")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.DisableMyTotp204Response{}, nil
}

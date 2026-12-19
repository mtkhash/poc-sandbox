package httpapi

import (
	"context"
	"errors"
	"fmt"

	"sns-api/internal/account/internal/core/verify"
	"sns-api/oapi"
)

// VerifyAPI は、メールの確認と変更の3つの操作
type VerifyAPI struct {
	Core     *verify.Service
	Caller   func(context.Context) (verify.User, error) // ログインしている人。付いていなければエラー
	ClientIP func(context.Context) string
	// 宛先に送れない理由（day95 ステップ4）。nil なら聞かない
	MailStatus func(ctx context.Context, email string) (string, error)
}

func (h *VerifyAPI) ConfirmEmailVerification(ctx context.Context, req oapi.ConfirmEmailVerificationRequestObject) (oapi.ConfirmEmailVerificationResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	err = h.Core.Confirm(ctx, who.ID, req.Body.Token)
	if errors.Is(err, verify.ErrInvalid) {
		// 別の人のリンク・期限切れ・使用済みを分けて言わない
		return oapi.ConfirmEmailVerification400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("token", "リンクが正しくないか、期限が切れたか、もう使われているか、ほかのアカウントのものです")}, nil
	}
	if errors.Is(err, verify.ErrEmailTaken) {
		return oapi.ConfirmEmailVerification409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("そのメールは、ほかのアカウントで確認済みです")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.ConfirmEmailVerification204Response{}, nil
}

func (h *VerifyAPI) ChangeMyEmail(ctx context.Context, req oapi.ChangeMyEmailRequestObject) (oapi.ChangeMyEmailResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	err = h.Core.Change(ctx, who, string(req.Body.Email), req.Body.Password, h.ClientIP(ctx))
	var tooMany *verify.TooManyError
	switch {
	case errors.As(err, &tooMany):
		secs := int(tooMany.Wait.Seconds()) + 1
		return oapi.ChangeMyEmail429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: oapi.LoginTooManyRequestsApplicationProblemPlusJSONResponse{
			Body:    problem(429, "Too Many Requests", fmt.Sprintf("試行が多すぎます。%d 秒待ってください", secs)),
			Headers: oapi.LoginTooManyRequestsResponseHeaders{RetryAfter: &secs},
		}}, nil
	case errors.Is(err, verify.ErrWrongPassword):
		return oapi.ChangeMyEmail403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスワードが違います")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.ChangeMyEmail202Response{}, nil
}

func (h *VerifyAPI) GetMyEmail(ctx context.Context, _ oapi.GetMyEmailRequestObject) (oapi.GetMyEmailResponseObject, error) {
	who, err := h.Caller(ctx)
	if err != nil {
		return nil, err
	}
	email, pending, err := h.Core.Mine(ctx, who.ID)
	if err != nil {
		return nil, err
	}
	var out oapi.MyEmail
	if email != "" {
		out.Email = &email
		r, err := h.undeliverable(ctx, email)
		if err != nil {
			return nil, err
		}
		out.EmailUndeliverable = (*oapi.MyEmailEmailUndeliverable)(r)
	}
	if pending != "" {
		out.Pending = &pending
		r, err := h.undeliverable(ctx, pending)
		if err != nil {
			return nil, err
		}
		out.PendingUndeliverable = (*oapi.MyEmailPendingUndeliverable)(r)
	}
	return oapi.GetMyEmail200JSONResponse(out), nil
}

// undeliverable は、送れない理由（送れるなら nil）
func (h *VerifyAPI) undeliverable(ctx context.Context, email string) (*string, error) {
	if h.MailStatus == nil {
		return nil, nil
	}
	r, err := h.MailStatus(ctx, email)
	if err != nil || r == "" {
		return nil, err
	}
	return &r, nil
}

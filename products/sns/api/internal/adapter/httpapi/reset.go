package httpapi

import (
	"context"
	"fmt"

	"sns-api/internal/core/reset"
	"sns-api/oapi"
)

// Reset は、パスワードのリセットの2つの操作
type Reset struct {
	Core     *reset.Service
	ClientIP func(context.Context) string
}

func (h *Reset) RequestPasswordReset(ctx context.Context, req oapi.RequestPasswordResetRequestObject) (oapi.RequestPasswordResetResponseObject, error) {
	if err := h.Core.Request(ctx, req.Body.Email, h.ClientIP(ctx)); err != nil {
		return nil, err
	}
	return oapi.RequestPasswordReset202Response{}, nil
}

func (h *Reset) ConfirmPasswordReset(ctx context.Context, req oapi.ConfirmPasswordResetRequestObject) (oapi.ConfirmPasswordResetResponseObject, error) {
	res, err := h.Core.Confirm(ctx, req.Body.Token, req.Body.Password)
	if err != nil {
		return nil, err
	}
	switch res.Outcome {
	case reset.Invalid:
		return oapi.ConfirmPasswordReset400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("token", "リンクが正しくないか、期限が切れたか、もう使われていません")}, nil
	case reset.Breached:
		return oapi.ConfirmPasswordReset422ApplicationProblemPlusJSONResponse{PasswordBreachedApplicationProblemPlusJSONResponse: oapi.PasswordBreachedApplicationProblemPlusJSONResponse(
			problem(422, "Unprocessable Content", fmt.Sprintf("このパスワードは、過去の漏えいのデータに %d 回出ています。ほかの人も試せるので、別のものにしてください", res.Seen)))}, nil
	}
	return oapi.ConfirmPasswordReset204Response{}, nil
}

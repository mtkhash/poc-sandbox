package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sns-api/internal/shared/httpenv"

	"sns-api/internal/account/internal/core/account"
	"sns-api/oapi"
)

// AccountAPI は、登録・ログイン・リフレッシュトークンの4つの操作
type AccountAPI struct {
	Core *account.Service
	Env  httpenv.Env
}

func toTokenPair(p account.TokenPair) oapi.TokenPair {
	return oapi.TokenPair{AccessToken: p.Access, RefreshToken: p.Refresh, TokenType: oapi.Bearer, ExpiresIn: p.ExpiresIn, DeviceToken: p.Device}
}

func (h *AccountAPI) CreateUser(ctx context.Context, req oapi.CreateUserRequestObject) (oapi.CreateUserResponseObject, error) {
	u, err := h.Core.Register(ctx, account.NewUser{Name: req.Body.Name, DisplayName: req.Body.DisplayName, Password: req.Body.Password, Email: req.Body.Email}, h.Env.ClientIP(ctx))
	var breached *account.BreachedError
	switch {
	case errors.As(err, &breached):
		return oapi.CreateUser422ApplicationProblemPlusJSONResponse{PasswordBreachedApplicationProblemPlusJSONResponse: oapi.PasswordBreachedApplicationProblemPlusJSONResponse(
			problem(422, "Unprocessable Content", fmt.Sprintf("このパスワードは、過去の漏えいのデータに %d 回出ています。ほかの人も試せるので、別のものにしてください", breached.Seen)))}, nil
	case errors.Is(err, account.ErrPasswordTooLong):
		return oapi.CreateUser400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("password", "UTF-8 で72バイト以内にしてください")}, nil
	case errors.Is(err, account.ErrNameTaken):
		return oapi.CreateUser409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("その名前はもう使われています")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.CreateUser201JSONResponse(oapi.Me{Id: u.ID, Name: u.Name, DisplayName: u.DisplayName, Bio: u.Bio, IsPrivate: u.IsPrivate, CreatedAt: u.CreatedAt}), nil
}

func (h *AccountAPI) CreateToken(ctx context.Context, req oapi.CreateTokenRequestObject) (oapi.CreateTokenResponseObject, error) {
	pair, err := h.Core.Login(ctx, req.Body.Name, req.Body.Password, req.Body.DeviceToken, h.Env.ClientIP(ctx))
	var tooMany *account.TooManyError
	var needMFA *account.MFARequiredError
	switch {
	case errors.As(err, &needMFA):
		return oapi.CreateToken202JSONResponse(oapi.MfaChallenge{MfaToken: needMFA.Ticket, ExpiresIn: needMFA.ExpiresIn}), nil
	case errors.As(err, &tooMany):
		secs := int(math.Ceil(tooMany.Wait.Seconds()))
		return oapi.CreateToken429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: oapi.LoginTooManyRequestsApplicationProblemPlusJSONResponse{
			Body:    problem(429, "Too Many Requests", fmt.Sprintf("ログインの試行が多すぎます。%d 秒待ってください", secs)),
			Headers: oapi.LoginTooManyRequestsResponseHeaders{RetryAfter: &secs},
		}}, nil
	case errors.Is(err, account.ErrBadCredentials):
		return oapi.CreateToken401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("名前かパスワードが違います")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.CreateToken200JSONResponse(toTokenPair(pair)), nil
}

func (h *AccountAPI) RefreshToken(ctx context.Context, req oapi.RefreshTokenRequestObject) (oapi.RefreshTokenResponseObject, error) {
	pair, err := h.Core.Refresh(ctx, req.Body.RefreshToken)
	if errors.Is(err, account.ErrRefreshInvalid) {
		return oapi.RefreshToken401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("リフレッシュトークンが使えません。もう一度ログインしてください")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.RefreshToken200JSONResponse(toTokenPair(pair)), nil
}

func (h *AccountAPI) RevokeToken(ctx context.Context, req oapi.RevokeTokenRequestObject) (oapi.RevokeTokenResponseObject, error) {
	if err := h.Core.Revoke(ctx, req.Body.RefreshToken); err != nil {
		return nil, err
	}
	return oapi.RevokeToken204Response{}, nil
}

// DeleteMe は、退会（day60 ステップ2）。受け付けた時点で入口は閉じ、中身は消す係が後で消す
func (h *AccountAPI) DeleteMe(ctx context.Context, req oapi.DeleteMeRequestObject) (oapi.DeleteMeResponseObject, error) {
	who, err := h.Env.Caller(ctx)
	if err != nil {
		return nil, err
	}
	err = h.Core.Withdraw(ctx, account.User{ID: who.ID, Name: who.Name}, req.Body.Password, h.Env.ClientIP(ctx))
	var many *account.TooManyError
	switch {
	case errors.As(err, &many):
		return oapi.DeleteMe429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: tooMany(many.Wait)}, nil
	case errors.Is(err, account.ErrNoPassword):
		return oapi.DeleteMe409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("パスワードのないアカウント（Google だけで登録）は、まだ退会の確かめ直しができません")}, nil
	case errors.Is(err, account.ErrBadCredentials):
		return oapi.DeleteMe403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスワードが違います")}, nil
	case errors.Is(err, account.ErrNotFound):
		return oapi.DeleteMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("利用者がいません")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.DeleteMe202Response{}, nil
}

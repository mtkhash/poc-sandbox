package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"sns-api/internal/shared/httpenv"
	"time"

	"sns-api/internal/account/internal/core/identity"
	"sns-api/oapi"
)

// IdentityAPI は、Google でのログイン・登録と、ひも付けの操作（day29）
type IdentityAPI struct {
	Core *identity.Service
	Env  httpenv.Env
}

func toTokens(t identity.Tokens) oapi.TokenPair {
	return oapi.TokenPair{AccessToken: t.Access, RefreshToken: t.Refresh, TokenType: oapi.Bearer, ExpiresIn: t.ExpiresIn}
}

// problemOf は、ID トークンを確かめられなかった理由を、仕様の 503・401 に入れられる Problem にする。503 のものは ok=true
func idpProblem(err error) (p oapi.Problem, unavailable bool) {
	switch {
	case errors.Is(err, identity.ErrDisabled):
		return problem(503, "Service Unavailable", "Google でのログインは設定されていません"), true
	case errors.Is(err, identity.ErrUnavailable):
		return problem(503, "Service Unavailable", "Google の公開鍵を取得できません"), true
	}
	return problem(401, "Unauthorized", "Google でのログインを確かめられませんでした"), false
}

func isIdPError(err error) bool {
	return errors.Is(err, identity.ErrDisabled) || errors.Is(err, identity.ErrUnavailable) || errors.Is(err, identity.ErrInvalid)
}

func (h *IdentityAPI) CreateTokenWithGoogle(ctx context.Context, req oapi.CreateTokenWithGoogleRequestObject) (oapi.CreateTokenWithGoogleResponseObject, error) {
	t, err := h.Core.Login(ctx, req.Body.IdToken, req.Body.Nonce)
	var needMFA *identity.MFARequiredError
	switch {
	case errors.As(err, &needMFA):
		return oapi.CreateTokenWithGoogle202JSONResponse(oapi.MfaChallenge{MfaToken: needMFA.Ticket, ExpiresIn: needMFA.ExpiresIn}), nil
	case isIdPError(err):
		p, unavailable := idpProblem(err)
		if unavailable {
			return oapi.CreateTokenWithGoogle503ApplicationProblemPlusJSONResponse{IdPUnavailableApplicationProblemPlusJSONResponse: oapi.IdPUnavailableApplicationProblemPlusJSONResponse(p)}, nil
		}
		return oapi.CreateTokenWithGoogle401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: oapi.UnauthorizedApplicationProblemPlusJSONResponse(p)}, nil
	case errors.Is(err, identity.ErrNotFound):
		return oapi.CreateTokenWithGoogle404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("この Google のアカウントは、まだ登録されていません")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.CreateTokenWithGoogle200JSONResponse(toTokens(t)), nil
}

func (h *IdentityAPI) CreateUserWithGoogle(ctx context.Context, req oapi.CreateUserWithGoogleRequestObject) (oapi.CreateUserWithGoogleResponseObject, error) {
	t, err := h.Core.Register(ctx, req.Body.IdToken, req.Body.Nonce, req.Body.Name, req.Body.DisplayName)
	switch {
	case isIdPError(err):
		p, unavailable := idpProblem(err)
		if unavailable {
			return oapi.CreateUserWithGoogle503ApplicationProblemPlusJSONResponse{IdPUnavailableApplicationProblemPlusJSONResponse: oapi.IdPUnavailableApplicationProblemPlusJSONResponse(p)}, nil
		}
		return oapi.CreateUserWithGoogle401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: oapi.UnauthorizedApplicationProblemPlusJSONResponse(p)}, nil
	case errors.Is(err, identity.ErrNameTaken):
		return oapi.CreateUserWithGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("その名前はもう使われています")}, nil
	case errors.Is(err, identity.ErrIdentityTaken):
		return oapi.CreateUserWithGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("この Google のアカウントは、もう登録されています。ログインしてください")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.CreateUserWithGoogle201JSONResponse(toTokens(t)), nil
}

func (h *IdentityAPI) ListIdentities(ctx context.Context, _ oapi.ListIdentitiesRequestObject) (oapi.ListIdentitiesResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := h.Core.List(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	out := oapi.Identities{HasPassword: ids.HasPassword, Identities: make([]oapi.Identity, 0, len(ids.Items))}
	for _, i := range ids.Items {
		out.Identities = append(out.Identities, oapi.Identity{Provider: oapi.IdentityProvider(i.Provider), Email: i.Email, CreatedAt: i.CreatedAt})
	}
	return oapi.ListIdentities200JSONResponse(out), nil
}

func (h *IdentityAPI) LinkGoogle(ctx context.Context, req oapi.LinkGoogleRequestObject) (oapi.LinkGoogleResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return nil, err
	}
	err = h.Core.Link(ctx, me.ID, req.Body.IdToken, req.Body.Nonce)
	switch {
	case isIdPError(err):
		p, unavailable := idpProblem(err)
		if unavailable {
			return oapi.LinkGoogle503ApplicationProblemPlusJSONResponse{IdPUnavailableApplicationProblemPlusJSONResponse: oapi.IdPUnavailableApplicationProblemPlusJSONResponse(p)}, nil
		}
		return oapi.LinkGoogle401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: oapi.UnauthorizedApplicationProblemPlusJSONResponse(p)}, nil
	case errors.Is(err, identity.ErrIdentityTaken):
		return oapi.LinkGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("この Google のアカウントは、別の利用者にひも付いています")}, nil
	case errors.Is(err, identity.ErrHasIdentity):
		return oapi.LinkGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("別の Google のアカウントがひも付いています。先に外してください")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.LinkGoogle204Response{}, nil
}

func (h *IdentityAPI) UnlinkGoogle(ctx context.Context, _ oapi.UnlinkGoogleRequestObject) (oapi.UnlinkGoogleResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return nil, err
	}
	err = h.Core.Unlink(ctx, me.ID)
	if errors.Is(err, identity.ErrLastLogin) {
		return oapi.UnlinkGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("パスワードがないので、外すとログインできなくなります")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.UnlinkGoogle204Response{}, nil
}

// BackchannelLogout は、IdP から直に届く logout token を受ける（day60 ステップ5）。応答はいつも Cache-Control: no-store（仕様の 2.8）。
// 確かめられない時の 400 には、詳しい理由を書かない（ログにだけ残す。偽造の手がかりにしない）。ログに名前・sub は書かない
func (h *IdentityAPI) BackchannelLogout(ctx context.Context, req oapi.BackchannelLogoutRequestObject) (oapi.BackchannelLogoutResponseObject, error) {
	noStore := "no-store"
	start := time.Now()
	ended, err := h.Core.BackchannelLogout(ctx, req.Body.LogoutToken)
	switch {
	case errors.Is(err, identity.ErrDisabled), errors.Is(err, identity.ErrUnavailable):
		p, _ := idpProblem(err)
		return oapi.BackchannelLogout503ApplicationProblemPlusJSONResponse{IdPUnavailableApplicationProblemPlusJSONResponse: oapi.IdPUnavailableApplicationProblemPlusJSONResponse(p)}, nil
	case errors.Is(err, identity.ErrInvalid):
		return oapi.BackchannelLogout400JSONResponse{Body: oapi.BackchannelLogoutError{Error: oapi.InvalidRequest}, Headers: oapi.BackchannelLogout400ResponseHeaders{CacheControl: &noStore}}, nil
	case err != nil:
		return nil, err
	}
	slog.InfoContext(ctx, "backchannel logout", "ended", ended, "ms", float64(time.Since(start).Microseconds())/1000)
	return oapi.BackchannelLogout200Response{Headers: oapi.BackchannelLogout200ResponseHeaders{CacheControl: &noStore}}, nil
}

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"sns-api/internal/account/internal/core/oauth"
	"sns-api/internal/shared/httpenv"
	"sns-api/oapi"
)

// OAuthAPI は、認可サーバーの口（day68 ステップ2）。
//
//	仕様（openapi.yaml）に載せる: BFF の同意の画面が JWT で呼ぶ 2 つ（checkOAuthRequest・grantOAuth）
//	手書き（Routes）: 外のクライアントが呼ぶ 4 つ。応答の形が RFC（6749・7591・8414）で決まり、problem+json ではないため
//
// Core が nil なら（OAUTH_SIGNING_KEY がない）全部 404
type OAuthAPI struct {
	Core *oauth.Service
	Env  httpenv.Env
	JWKS []byte
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func toRequest(b oapi.OAuthAuthorizeRequest) oauth.Request {
	return oauth.Request{ClientID: str(b.ClientId), RedirectURI: str(b.RedirectUri), ResponseType: str(b.ResponseType), CodeChallenge: str(b.CodeChallenge),
		CodeChallengeMethod: str(b.CodeChallengeMethod), Resource: str(b.Resource), Scope: str(b.Scope), State: str(b.State)}
}

const oauthOff = "OAuth は設定されていません（OAUTH_SIGNING_KEY）"

func (h *OAuthAPI) CheckOAuthRequest(ctx context.Context, req oapi.CheckOAuthRequestRequestObject) (oapi.CheckOAuthRequestResponseObject, error) {
	if h.Core == nil {
		return oapi.CheckOAuthRequest404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound(oauthOff)}, nil
	}
	if _, err := h.Env.Caller(ctx); err != nil {
		return oapi.CheckOAuthRequest401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	c, err := h.Core.Check(ctx, toRequest(*req.Body))
	var nr *oauth.NoRedirectError
	var re *oauth.RedirectError
	switch {
	case errors.As(err, &nr):
		return oapi.CheckOAuthRequest400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("clientId", nr.Reason)}, nil
	case errors.As(err, &re):
		r := re.URL
		return oapi.CheckOAuthRequest200JSONResponse{ErrorRedirect: &r, Scopes: []oapi.OAuthConsentScopes{}}, nil
	case err != nil:
		return nil, err
	}
	scopes := make([]oapi.OAuthConsentScopes, 0, len(c.Scopes))
	for _, s := range c.Scopes {
		scopes = append(scopes, oapi.OAuthConsentScopes(s))
	}
	return oapi.CheckOAuthRequest200JSONResponse{ClientId: c.Client.ID, ClientName: c.Client.Name, RedirectUri: c.RedirectURI, Scopes: scopes, Resource: c.Resource}, nil
}

func (h *OAuthAPI) GrantOAuth(ctx context.Context, req oapi.GrantOAuthRequestObject) (oapi.GrantOAuthResponseObject, error) {
	if h.Core == nil {
		return oapi.GrantOAuth404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound(oauthOff)}, nil
	}
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.GrantOAuth401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	b := req.Body
	r := oauth.Request{ClientID: str(b.ClientId), RedirectURI: str(b.RedirectUri), ResponseType: str(b.ResponseType), CodeChallenge: str(b.CodeChallenge),
		CodeChallengeMethod: str(b.CodeChallengeMethod), Resource: str(b.Resource), Scope: str(b.Scope), State: str(b.State)}
	loc, err := h.Core.Grant(ctx, me.ID, r, b.Approve)
	var nr *oauth.NoRedirectError
	var re *oauth.RedirectError
	switch {
	case errors.As(err, &nr):
		return oapi.GrantOAuth400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("clientId", nr.Reason)}, nil
	case errors.As(err, &re):
		return oapi.GrantOAuth200JSONResponse{Redirect: re.URL}, nil
	case err != nil:
		return nil, err
	}
	slog.InfoContext(ctx, "oauth grant", "client", r.ClientID, "approve", b.Approve, "scope", r.Scope, "resource", r.Resource)
	return oapi.GrantOAuth200JSONResponse{Redirect: loc}, nil
}

// ---- 手書きの窓口 ----

// Routes は、外のクライアントが呼ぶ窓口を mux に足す。edge（nginx）がこの 4 つのパスだけを Go に回す
func (h *OAuthAPI) Routes(mux *http.ServeMux) {
	if h.Core == nil {
		return
	}
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.metadata)
	mux.HandleFunc("GET /oauth/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/jwk-set+json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(h.JWKS)
	})
	mux.HandleFunc("POST /oauth/token", h.token)
	mux.HandleFunc("POST /oauth/register", h.register)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store") // トークンを作り置きさせない（RFC 6749 5.1）
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func oauthError(w http.ResponseWriter, status int, code, desc string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": desc})
}

// metadata は RFC 8414。中の issuer は、クライアントが組み立てた URL と同じでなければ使われない（MCP の仕様）
func (h *OAuthAPI) metadata(w http.ResponseWriter, _ *http.Request) {
	iss := h.Core.Issuer
	w.Header().Set("Access-Control-Allow-Origin", "*") // 公開の情報。ブラウザで動くクライアントも読めるように
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         iss,
		"authorization_endpoint":                         iss + "/oauth/authorize",
		"token_endpoint":                                 iss + "/oauth/token",
		"registration_endpoint":                          iss + "/oauth/register",
		"jwks_uri":                                       iss + "/oauth/jwks",
		"scopes_supported":                               oauth.Scopes,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token", oauth.GrantTokenExchange},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_basic", "client_secret_post"}, // 秘密は交換のクライアントだけ（day68 ステップ3）
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

func (h *OAuthAPI) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		oauthError(w, http.StatusBadRequest, "invalid_request", "本文は application/x-www-form-urlencoded にしてください")
		return
	}
	f := r.PostForm
	// クライアントの秘密は Basic（RFC 6749 2.3.1。ID と秘密は URL エンコードしてから Basic にする）か本文（client_secret_post）。day68 ステップ3
	clientID, secret := f.Get("client_id"), f.Get("client_secret")
	if u, p, ok := r.BasicAuth(); ok {
		clientID, _ = url.QueryUnescape(u)
		secret, _ = url.QueryUnescape(p)
	}
	t, err := h.Core.Token(r.Context(), oauth.TokenRequest{GrantType: f.Get("grant_type"), Code: f.Get("code"), Verifier: f.Get("code_verifier"),
		RedirectURI: f.Get("redirect_uri"), ClientID: clientID, Resource: f.Get("resource"), RefreshToken: f.Get("refresh_token"), Scope: f.Get("scope"),
		ClientSecret: secret, SubjectToken: f.Get("subject_token"), SubjectTokenType: f.Get("subject_token_type"), Audience: f.Get("audience")})
	var te *oauth.TokenError
	var ce *oauth.ClientAuthError
	if errors.As(err, &ce) {
		slog.WarnContext(r.Context(), "oauth token refused", "grant", f.Get("grant_type"), "client", clientID, "error", "invalid_client")
		w.Header().Set("WWW-Authenticate", `Basic realm="sns-oauth"`) // RFC 6749 5.2: 身元の失敗は 401
		oauthError(w, http.StatusUnauthorized, "invalid_client", ce.Description)
		return
	}
	if errors.As(err, &te) {
		slog.WarnContext(r.Context(), "oauth token refused", "grant", f.Get("grant_type"), "client", f.Get("client_id"), "error", te.Code, "desc", te.Description)
		oauthError(w, http.StatusBadRequest, te.Code, te.Description)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth token", "err", err)
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	if t.IssuedTokenType != "" { // 交換（RFC 8693 2.2.1）。refresh は出さない
		slog.InfoContext(r.Context(), "oauth token exchanged", "actor", clientID, "scope", t.Scope)
		writeJSON(w, http.StatusOK, map[string]any{"access_token": t.Access, "issued_token_type": t.IssuedTokenType, "token_type": "Bearer", "expires_in": t.ExpiresIn, "scope": t.Scope})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": t.Access, "token_type": "Bearer", "expires_in": t.ExpiresIn, "refresh_token": t.Refresh, "scope": t.Scope})
}

// register は RFC 7591（DCR）。2026-07-28 の MCP では非推奨（CIMD を推す）だが、CIMD に対応しないクライアントのために受ける
func (h *OAuthAPI) register(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ClientName              string   `json:"client_name"`
		RedirectURIs            []string `json:"redirect_uris"`
		ApplicationType         string   `json:"application_type"`
		GrantTypes              []string `json:"grant_types"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&b); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "JSON が読めません")
		return
	}
	c, appType, err := h.Core.Register(r.Context(), oauth.Registration{Name: b.ClientName, RedirectURIs: b.RedirectURIs, ApplicationType: b.ApplicationType,
		GrantTypes: b.GrantTypes, TokenAuthMethod: b.TokenEndpointAuthMethod})
	var re *oauth.RegisterError
	if errors.As(err, &re) {
		oauthError(w, http.StatusBadRequest, re.Code, re.Description)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "oauth register", "err", err)
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	slog.InfoContext(r.Context(), "oauth client registered", "client", c.ID, "name", c.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"client_id": c.ID, "client_name": c.Name, "redirect_uris": c.RedirectURIs, "application_type": appType,
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "token_endpoint_auth_method": "none"})
}

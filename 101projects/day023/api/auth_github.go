package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"board-api/oapi"
)

// GitHub の OAuth（OIDC ではない）。day13 では Supabase Auth がこの中身を全部行っていた。
//
//	① /auth/github/start   … state と PKCE の値を作って Cookie に置き、GitHub の同意画面へ
//	② /auth/github/callback … state を確かめ、③ code を GitHub のトークンに替え（サーバーから。ブラウザを通さない）、
//	                           ④ そのトークンで /user を聞き、⑤ users にひも付け、⑥ セッションを始める

type githubConfig struct {
	clientID     string
	clientSecret string
	redirectURL  string // GitHub に登録した Authorization callback URL と同じ
	authorizeURL string
	tokenURL     string
	apiURL       string
}

const githubCookie = "gh_oauth"

var githubHTTP = &http.Client{Timeout: 10 * time.Second}

func (s *server) GithubStart(_ context.Context, _ oapi.GithubStartRequestObject) (oapi.GithubStartResponseObject, error) {
	state, _ := newToken()    // ログインのすり替え（CSRF）を防ぐ。戻ってきた時に Cookie と同じかを見る
	verifier, _ := newToken() // PKCE。code が途中で盗まれても、これがないとトークンに替えられない
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {s.gh.clientID},
		"redirect_uri":          {s.gh.redirectURL},
		"scope":                 {""}, // 公開されている情報（id・login）だけで足りる。メールや repo の権限は求めない
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	loc := s.gh.authorizeURL + "?" + q.Encode()
	cookie := (&http.Cookie{
		Name: githubCookie, Value: state + "." + verifier, Path: "/auth/github", MaxAge: 600,
		HttpOnly: true, Secure: s.cfg.cookieSecure,
		SameSite: http.SameSiteLaxMode, // github.com から戻る（別のサイトからの、画面ごとの GET）時にも付けるため Lax。Strict だと付かない
	}).String()
	return oapi.GithubStart302Response{Headers: oapi.GithubStart302ResponseHeaders{Location: &loc, SetCookie: &cookie}}, nil
}

// githubCallbackOK は、Set-Cookie を2つ（セッションの sid と、gh_oauth を消す）返すための応答。
// 生成した GithubCallback302Response はヘッダーを1つしか持てない（w.Header().Set）ので、自分で書く
type githubCallbackOK struct{ cookies []string }

func (r githubCallbackOK) VisitGithubCallbackResponse(w http.ResponseWriter) error {
	for _, c := range r.cookies {
		w.Header().Add("Set-Cookie", c)
	}
	w.Header().Set("Location", "/me")
	w.WriteHeader(http.StatusFound)
	return nil
}

func (s *server) GithubCallback(ctx context.Context, req oapi.GithubCallbackRequestObject) (oapi.GithubCallbackResponseObject, error) {
	bad := func(detail string) (oapi.GithubCallbackResponseObject, error) {
		return oapi.GithubCallback400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: oapi.BadRequestApplicationProblemPlusJSONResponse(problem(400, "Bad Request", detail))}, nil
	}
	p := req.Params
	if p.Error != nil {
		return bad("GitHub でのログインが取り消されました: " + *p.Error)
	}
	if p.Code == nil || p.State == nil {
		return bad("code と state が要ります")
	}
	// ② state を、ブラウザの Cookie（① で置いたもの）と比べる。Cookie は strict ハンドラーに渡らないので、ctx から読む
	raw, _ := ctx.Value(githubCookieKey).(string)
	state, verifier, ok := strings.Cut(raw, ".")
	if !ok || subtle.ConstantTimeCompare([]byte(state), []byte(*p.State)) != 1 {
		return bad("state が一致しません。もう一度ログインを始めてください")
	}

	// ③ code を GitHub のアクセストークンに替える
	ghToken, err := s.exchangeGitHubCode(ctx, *p.Code, verifier)
	if err != nil {
		slog.WarnContext(ctx, "github token exchange", "err", err)
		return oapi.GithubCallback401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("GitHub でのログインを確かめられませんでした")}, nil
	}
	// ④ そのトークンで「誰か」を聞く。OIDC なら ID トークン（署名付きの JWT）に書いてあるが、GitHub は API に聞くしかない
	ghUser, err := s.fetchGitHubUser(ctx, ghToken)
	if err != nil {
		return nil, err
	}
	// GitHub のトークンはここで捨てる（保存しない。day13 では provider_token としてブラウザまで届いていた）

	// ⑤ users にひも付ける。名前ではなく GitHub の数字の id で探す（login は変えられるので）
	u, err := s.store.userByGitHub(ctx, ghUser.ID)
	if errors.Is(err, errNotFound) {
		u, err = s.store.createGitHubUser(ctx, ghUser.Login, ghUser.ID)
	}
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "github login", "github_id", ghUser.ID, "github_login", ghUser.Login, "user", u.Name)

	// ⑥ ステップ1と同じセッションを始める
	token, hash := newToken()
	if err := s.store.createSession(ctx, hash, u.Id, time.Now().Add(s.cfg.sessionTTL)); err != nil {
		return nil, err
	}
	clear := (&http.Cookie{Name: githubCookie, Value: "", Path: "/auth/github", MaxAge: -1, HttpOnly: true, Secure: s.cfg.cookieSecure, SameSite: http.SameSiteLaxMode}).String()
	return githubCallbackOK{cookies: []string{sessionCookieFor(s.cfg, token, int(s.cfg.sessionTTL.Seconds())), clear}}, nil
}

// exchangeGitHubCode は ③。サーバーから GitHub へ、code・client_secret・code_verifier を送る（ブラウザは秘密の値を見ない）
func (s *server) exchangeGitHubCode(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"client_id":     {s.gh.clientID},
		"client_secret": {s.gh.clientSecret},
		"code":          {code},
		"redirect_uri":  {s.gh.redirectURL},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.gh.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := githubHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var body struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		Scope       string `json:"scope"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return "", err
	}
	// GitHub は code が違う時なども 200 で返し、本文の error で知らせる
	if body.Error != "" || body.AccessToken == "" {
		return "", fmt.Errorf("status %d: %s: %s", res.StatusCode, body.Error, body.Description)
	}
	slog.InfoContext(ctx, "github token", "token_type", body.TokenType, "scope", body.Scope, "prefix", body.AccessToken[:4])
	return body.AccessToken, nil
}

type githubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

// fetchGitHubUser は ④。GET https://api.github.com/user
func (s *server) fetchGitHubUser(ctx context.Context, token string) (githubUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.gh.apiURL+"/user", nil)
	if err != nil {
		return githubUser{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := githubHTTP.Do(req)
	if err != nil {
		return githubUser{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return githubUser{}, fmt.Errorf("github /user: status %d", res.StatusCode)
	}
	var u githubUser
	if err := json.NewDecoder(res.Body).Decode(&u); err != nil {
		return githubUser{}, err
	}
	if u.ID == 0 {
		return githubUser{}, errors.New("github /user: id がない")
	}
	return u, nil
}

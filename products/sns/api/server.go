package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"sns-api/internal/adapter/httpapi"
	"sns-api/internal/adapter/nextjs"
	"sns-api/internal/core/verify"
	"sns-api/oapi"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// server は生成した StrictServerInterface を満たす。返せるのは、仕様に書いた状態コードの型だけ。
type server struct {
	store  *store
	cfg    authConfig
	notify *nextjs.Notifier
	google *oidcVerifier // Google でのログイン（day29）。クライアント ID がなければ nil
	rs     *redisBuckets // 回数のバケツの置き場所（day34 ステップ3）。nil ならメモリ
	fail   failMode
	logins *loginLimiter // ログインの試行の回数（day31 ステップ2）
	pwned  *pwnedChecker // 漏えい済みのパスワード（day31 ステップ3）。PWNED_PASSWORDS_URL が off なら nil
	// core に移した機能（day35）。埋め込んだ型のメソッドが、StrictServerInterface の該当の操作を満たす
	*httpapi.ResetAPI                  // パスワードのリセット（day31 ステップ4）
	*httpapi.VerifyAPI                 // メールの確認と変更（day32）
	*httpapi.FollowAPI                 // フォローと承認
	*httpapi.UserAPI                   // 自分・プロフィール・部品としての利用者
	*httpapi.PostAPI                   // 投稿・いいね・タイムライン・部品としての投稿
	*httpapi.AIAPI                     // 判定・要約
	verifySvc          *verify.Service // 登録の時に、メールの確認を始める
}

var _ oapi.StrictServerInterface = (*server)(nil)

func problem(status int, title, detail string) oapi.Problem {
	return oapi.Problem{Type: "about:blank", Title: title, Status: status, Detail: &detail}
}

func notFound(detail string) oapi.NotFoundApplicationProblemPlusJSONResponse {
	return oapi.NotFoundApplicationProblemPlusJSONResponse(problem(404, "Not Found", detail))
}

func unauthorized(detail string) oapi.UnauthorizedApplicationProblemPlusJSONResponse {
	return oapi.UnauthorizedApplicationProblemPlusJSONResponse(problem(401, "Unauthorized", detail))
}

func forbidden(detail string) oapi.ForbiddenApplicationProblemPlusJSONResponse {
	return oapi.ForbiddenApplicationProblemPlusJSONResponse(problem(403, "Forbidden", detail))
}

func badRequest(field, message string) oapi.BadRequestApplicationProblemPlusJSONResponse {
	detail := "リクエストが仕様に合いません"
	errs := []oapi.FieldError{{Field: field, Code: oapi.Invalid, Message: message}}
	return oapi.BadRequestApplicationProblemPlusJSONResponse{Type: "about:blank", Title: "Bad Request", Status: 400, Detail: &detail, Errors: &errs}
}

// mustPrincipal は、security のある操作なのに「誰か」が付いていない時（仕様の security の書き忘れなど）に止める（day23 と同じ）
var errNoPrincipal = errors.New("ログインしていません")

func mustPrincipal(ctx context.Context) (principal, error) {
	p, ok := principalFrom(ctx)
	if !ok {
		return principal{}, errNoPrincipal
	}
	return p, nil
}

// ---- 登録・ログイン ----

func (s *server) CreateUser(ctx context.Context, req oapi.CreateUserRequestObject) (oapi.CreateUserResponseObject, error) {
	// 漏えい済みのパスワードを断る（day31 ステップ3）。HIBP に届かない時は、登録を止めずに通し、ログに残す（よそが落ちると登録も止まる、にしない）
	if s.pwned != nil {
		n, err := s.pwned.count(ctx, normalizePassword(req.Body.Password))
		if err != nil {
			slog.WarnContext(ctx, "pwned passwords unavailable", "err", err)
		} else if n > 0 {
			return oapi.CreateUser422ApplicationProblemPlusJSONResponse{PasswordBreachedApplicationProblemPlusJSONResponse: oapi.PasswordBreachedApplicationProblemPlusJSONResponse(
				problem(422, "Unprocessable Content", fmt.Sprintf("このパスワードは、過去の漏えいのデータに %d 回出ています。ほかの人も試せるので、別のものにしてください", n)))}, nil
		}
	}
	hash, err := hashPassword(req.Body.Password)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return oapi.CreateUser400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("password", "UTF-8 で72バイト以内にしてください")}, nil
	}
	if err != nil {
		return nil, err
	}
	u, err := s.store.createUser(ctx, *req.Body, hash)
	if errors.Is(err, errNameTaken) {
		return oapi.CreateUser409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: oapi.ConflictApplicationProblemPlusJSONResponse(problem(409, "Conflict", "その名前はもう使われています"))}, nil
	}
	if err != nil {
		return nil, err
	}
	// メールは確認が済むまで使わない（day32 ステップ2）。day31 は、そのまま users.email に入れ、使われていれば 409 を返したので、
	// 打ち間違えた先の人がリセットで取れ、先に他人のメールで登録すれば本人が登録できず、409 で登録の有無も分かった
	if req.Body.Email != nil {
		if err := s.verifySvc.Start(ctx, verify.User{ID: u.Id, Name: u.Name}, *req.Body.Email, clientIP(ctx)); err != nil {
			return nil, err
		}
	}
	return oapi.CreateUser201JSONResponse(u), nil
}

// tokenPair は、今の世代（day32 ステップ4）を入れたアクセストークンと、リフレッシュトークンの組
func (s *server) tokenPair(ctx context.Context, u oapi.Me, refresh string) (oapi.TokenPair, error) {
	gen, err := s.store.tokenGeneration(ctx, u.Id)
	if err != nil {
		return oapi.TokenPair{}, err
	}
	access, err := issueAccessToken(s.cfg, u, gen)
	if err != nil {
		return oapi.TokenPair{}, err
	}
	return oapi.TokenPair{AccessToken: access, RefreshToken: refresh, TokenType: oapi.Bearer, ExpiresIn: int(s.cfg.accessTTL.Seconds())}, nil
}

func (s *server) CreateToken(ctx context.Context, req oapi.CreateTokenRequestObject) (oapi.CreateTokenResponseObject, error) {
	trusted := trustedDevice(s.cfg, req.Body.DeviceToken, req.Body.Name)
	wait, err := s.logins.allow(ctx, req.Body.Name, clientIP(ctx), trusted)
	if err != nil {
		return nil, err
	}
	if wait > 0 {
		secs := int(math.Ceil(wait.Seconds()))
		slog.WarnContext(ctx, "login limited", "name", req.Body.Name, "ip", clientIP(ctx), "trusted_device", trusted, "retry_after", secs)
		return oapi.CreateToken429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: oapi.LoginTooManyRequestsApplicationProblemPlusJSONResponse{
			Body:    problem(429, "Too Many Requests", fmt.Sprintf("ログインの試行が多すぎます。%d 秒待ってください", secs)),
			Headers: oapi.LoginTooManyRequestsResponseHeaders{RetryAfter: &secs},
		}}, nil
	}
	u, ok, err := checkPassword(ctx, s.store, req.Body.Name, req.Body.Password)
	if err != nil {
		return nil, err
	}
	if !ok {
		return oapi.CreateToken401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("名前かパスワードが違います")}, nil
	}
	refresh, hash := newToken()
	if err := s.store.createRefresh(ctx, hash, u.Id, uuid.New(), time.Now().Add(s.cfg.refreshTTL)); err != nil {
		return nil, err
	}
	pair, err := s.tokenPair(ctx, u, refresh)
	if err != nil {
		return nil, err
	}
	device, err := issueDeviceToken(s.cfg, u.Name)
	if err != nil {
		return nil, err
	}
	pair.DeviceToken = &device
	return oapi.CreateToken200JSONResponse(pair), nil
}

func (s *server) RefreshToken(ctx context.Context, req oapi.RefreshTokenRequestObject) (oapi.RefreshTokenResponseObject, error) {
	refresh, hash := newToken()
	u, err := s.store.rotateRefresh(ctx, hashToken(req.Body.RefreshToken), hash, time.Now().Add(s.cfg.refreshTTL))
	if errors.Is(err, errRefreshInvalid) {
		return oapi.RefreshToken401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("リフレッシュトークンが使えません。もう一度ログインしてください")}, nil
	}
	if err != nil {
		return nil, err
	}
	pair, err := s.tokenPair(ctx, u, refresh)
	if err != nil {
		return nil, err
	}
	return oapi.RefreshToken200JSONResponse(pair), nil
}

func (s *server) RevokeToken(ctx context.Context, req oapi.RevokeTokenRequestObject) (oapi.RevokeTokenResponseObject, error) {
	if err := s.store.revokeRefresh(ctx, hashToken(req.Body.RefreshToken)); err != nil {
		return nil, err
	}
	return oapi.RevokeToken204Response{}, nil
}

// verifyGoogle は、ID トークンを確かめる。だめな時は、仕様の 401・503 にそのまま入れられる Problem を返す（day29）。
// 確かめるのは BFF ではなくここ。BFF が乗っ取られても、Google が署名していない ID トークンではログインできない
func (s *server) verifyGoogle(ctx context.Context, idToken, nonce string) (googleClaims, *oapi.Problem) {
	if s.google == nil {
		p := problem(503, "Service Unavailable", "Google でのログインは設定されていません")
		return googleClaims{}, &p
	}
	c, err := s.google.verify(ctx, idToken, nonce)
	if errors.Is(err, errIdPUnavailable) {
		slog.WarnContext(ctx, "google", "err", err)
		p := problem(503, "Service Unavailable", "Google の公開鍵を取得できません")
		return googleClaims{}, &p
	}
	if err != nil {
		// 何が違ったかはログにだけ残す（外に詳しく返すと、偽造の手がかりになる）
		slog.InfoContext(ctx, "google id token rejected", "err", err)
		p := problem(401, "Unauthorized", "Google でのログインを確かめられませんでした")
		return googleClaims{}, &p
	}
	return c, nil
}

// login は、利用者にリフレッシュトークンの鎖を新しく作り、組を返す（名前とパスワード・Google で同じ）
func (s *server) login(ctx context.Context, u oapi.Me) (oapi.TokenPair, error) {
	refresh, hash := newToken()
	if err := s.store.createRefresh(ctx, hash, u.Id, uuid.New(), time.Now().Add(s.cfg.refreshTTL)); err != nil {
		return oapi.TokenPair{}, err
	}
	return s.tokenPair(ctx, u, refresh)
}

// CreateTokenWithGoogle は、Google の ID トークンでログインする。ひも付いた利用者がいなければ 404（BFF が名前を選ぶ画面へ送る）
func (s *server) CreateTokenWithGoogle(ctx context.Context, req oapi.CreateTokenWithGoogleRequestObject) (oapi.CreateTokenWithGoogleResponseObject, error) {
	c, p := s.verifyGoogle(ctx, req.Body.IdToken, req.Body.Nonce)
	if p != nil && p.Status == 503 {
		return oapi.CreateTokenWithGoogle503ApplicationProblemPlusJSONResponse{IdPUnavailableApplicationProblemPlusJSONResponse: oapi.IdPUnavailableApplicationProblemPlusJSONResponse(*p)}, nil
	}
	if p != nil {
		return oapi.CreateTokenWithGoogle401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: oapi.UnauthorizedApplicationProblemPlusJSONResponse(*p)}, nil
	}
	// ひも付けは sub で引く。メールでは引かない（メールが同じでも、別の人の口座かもしれない。ステップ3）
	u, err := s.store.userByIdentity(ctx, "google", c.Subject)
	if errors.Is(err, errNotFound) {
		return oapi.CreateTokenWithGoogle404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("この Google のアカウントは、まだ登録されていません")}, nil
	}
	if err != nil {
		return nil, err
	}
	pair, err := s.login(ctx, u)
	if err != nil {
		return nil, err
	}
	return oapi.CreateTokenWithGoogle200JSONResponse(pair), nil
}

func (s *server) CreateUserWithGoogle(ctx context.Context, req oapi.CreateUserWithGoogleRequestObject) (oapi.CreateUserWithGoogleResponseObject, error) {
	c, p := s.verifyGoogle(ctx, req.Body.IdToken, req.Body.Nonce)
	if p != nil && p.Status == 503 {
		return oapi.CreateUserWithGoogle503ApplicationProblemPlusJSONResponse{IdPUnavailableApplicationProblemPlusJSONResponse: oapi.IdPUnavailableApplicationProblemPlusJSONResponse(*p)}, nil
	}
	if p != nil {
		return oapi.CreateUserWithGoogle401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: oapi.UnauthorizedApplicationProblemPlusJSONResponse(*p)}, nil
	}
	u, err := s.store.createUserWithIdentity(ctx, "google", c.Subject, req.Body.Name, req.Body.DisplayName, c.Email, c.EmailVerified)
	if errors.Is(err, errNameTaken) {
		return oapi.CreateUserWithGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("その名前はもう使われています")}, nil
	}
	if errors.Is(err, errIdentityTaken) {
		return oapi.CreateUserWithGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("この Google のアカウントは、もう登録されています。ログインしてください")}, nil
	}
	if err != nil {
		return nil, err
	}
	pair, err := s.login(ctx, u)
	if err != nil {
		return nil, err
	}
	return oapi.CreateUserWithGoogle201JSONResponse(pair), nil
}

func (s *server) ListIdentities(ctx context.Context, _ oapi.ListIdentitiesRequestObject) (oapi.ListIdentitiesResponseObject, error) {
	me, err := mustPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.store.identities(ctx, me.id)
	if err != nil {
		return nil, err
	}
	return oapi.ListIdentities200JSONResponse(out), nil
}

// LinkGoogle は、ログインしている本人に Google のアカウントをつなぐ。ID トークンは、つなぐために本人が Google でもう一度ログインして出したもの
func (s *server) LinkGoogle(ctx context.Context, req oapi.LinkGoogleRequestObject) (oapi.LinkGoogleResponseObject, error) {
	me, err := mustPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	c, p := s.verifyGoogle(ctx, req.Body.IdToken, req.Body.Nonce)
	if p != nil && p.Status == 503 {
		return oapi.LinkGoogle503ApplicationProblemPlusJSONResponse{IdPUnavailableApplicationProblemPlusJSONResponse: oapi.IdPUnavailableApplicationProblemPlusJSONResponse(*p)}, nil
	}
	if p != nil {
		return oapi.LinkGoogle401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: oapi.UnauthorizedApplicationProblemPlusJSONResponse(*p)}, nil
	}
	err = s.store.linkIdentity(ctx, me.id, "google", c.Subject, c.Email, c.EmailVerified)
	switch {
	case errors.Is(err, errIdentityTaken):
		return oapi.LinkGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("この Google のアカウントは、別の利用者にひも付いています")}, nil
	case errors.Is(err, errHasIdentity):
		return oapi.LinkGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("別の Google のアカウントがひも付いています。先に外してください")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.LinkGoogle204Response{}, nil
}

func (s *server) UnlinkGoogle(ctx context.Context, _ oapi.UnlinkGoogleRequestObject) (oapi.UnlinkGoogleResponseObject, error) {
	me, err := mustPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	err = s.store.unlinkIdentity(ctx, me.id, "google")
	if errors.Is(err, errLastLogin) {
		return oapi.UnlinkGoogle409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("パスワードがないので、外すとログインできなくなります")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.UnlinkGoogle204Response{}, nil
}

func conflict(detail string) oapi.ConflictApplicationProblemPlusJSONResponse {
	return oapi.ConflictApplicationProblemPlusJSONResponse(problem(409, "Conflict", detail))
}

// ---- 自分 ----

// ---- プロフィールとフォロー ----

// ---- 投稿 ----

// ---- AI（day28） ----

// ---- ページング ----

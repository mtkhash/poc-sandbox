package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"sns-api/internal/adapter/httpapi"
	"sns-api/internal/core/verify"
	"sns-api/oapi"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const defaultLimit = 20 // 仕様の Limit の default。生成したコードも検証のミドルウェアも、既定値を入れてくれない（day23 と同じ）

// server は生成した StrictServerInterface を満たす。返せるのは、仕様に書いた状態コードの型だけ。
type server struct {
	store  *store
	cfg    authConfig
	notify *notifier
	ai     *ai           // Claude API（day28）。キーがなければ nil
	google *oidcVerifier // Google でのログイン（day29）。クライアント ID がなければ nil
	rs     *redisBuckets // 回数のバケツの置き場所（day34 ステップ3）。nil ならメモリ
	fail   failMode
	logins *loginLimiter // ログインの試行の回数（day31 ステップ2）
	pwned  *pwnedChecker // 漏えい済みのパスワード（day31 ステップ3）。PWNED_PASSWORDS_URL が off なら nil
	// core に移した機能（day35）。埋め込んだ型のメソッドが、StrictServerInterface の該当の操作を満たす
	*httpapi.Reset                  // パスワードのリセット（day31 ステップ4）
	*httpapi.Verify                 // メールの確認と変更（day32）
	verifySvc       *verify.Service // 登録の時に、メールの確認を始める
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

func (s *server) GetMe(ctx context.Context, _ oapi.GetMeRequestObject) (oapi.GetMeResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.GetMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	u, err := s.store.meByID(ctx, p.id)
	if errors.Is(err, errNotFound) {
		return oapi.GetMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("利用者がいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.GetMe200JSONResponse(u), nil
}

func (s *server) UpdateMe(ctx context.Context, req oapi.UpdateMeRequestObject) (oapi.UpdateMeResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.UpdateMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	u, err := s.store.updateMe(ctx, p.id, *req.Body)
	if errors.Is(err, errNotFound) {
		return oapi.UpdateMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("利用者がいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	s.notify.tags(ctx, userTag(u.Name), postsTag(u.Name)) // 鍵の有無・表示名は、投稿の一覧の見え方にも効く
	return oapi.UpdateMe200JSONResponse(u), nil
}

func (s *server) ListFollowRequests(ctx context.Context, _ oapi.ListFollowRequestsRequestObject) (oapi.ListFollowRequestsResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.ListFollowRequests401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	list, err := s.store.followRequests(ctx, p.id)
	if err != nil {
		return nil, err
	}
	return oapi.ListFollowRequests200JSONResponse(list), nil
}

func (s *server) ApproveFollowRequest(ctx context.Context, req oapi.ApproveFollowRequestRequestObject) (oapi.ApproveFollowRequestResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.ApproveFollowRequest401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = s.store.answerRequest(ctx, p.id, req.Name, true)
	if errors.Is(err, errNotFound) {
		return oapi.ApproveFollowRequest404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その人からの承認待ちはありません")}, nil
	}
	if err != nil {
		return nil, err
	}
	s.notify.tags(ctx, userTag(p.name), userTag(req.Name))
	return oapi.ApproveFollowRequest204Response{}, nil
}

func (s *server) RejectFollowRequest(ctx context.Context, req oapi.RejectFollowRequestRequestObject) (oapi.RejectFollowRequestResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.RejectFollowRequest401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = s.store.answerRequest(ctx, p.id, req.Name, false)
	if errors.Is(err, errNotFound) {
		return oapi.RejectFollowRequest404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その人からの承認待ちはありません")}, nil
	}
	if err != nil {
		return nil, err
	}
	s.notify.tags(ctx, userTag(p.name), userTag(req.Name))
	return oapi.RejectFollowRequest204Response{}, nil
}

// ---- プロフィールとフォロー ----

func (s *server) GetProfile(ctx context.Context, req oapi.GetProfileRequestObject) (oapi.GetProfileResponseObject, error) {
	prof, err := s.store.profile(ctx, viewerID(ctx), req.Name)
	if errors.Is(err, errNotFound) {
		return oapi.GetProfile404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.GetProfile200JSONResponse(prof), nil
}

func (s *server) Follow(ctx context.Context, req oapi.FollowRequestObject) (oapi.FollowResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.Follow401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	id, private, err := s.store.userRef(ctx, req.Name)
	if errors.Is(err, errNotFound) {
		return oapi.Follow404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	if id == p.id {
		return oapi.Follow400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("name", "自分はフォローできません")}, nil
	}
	st, err := s.store.follow(ctx, p.id, id, private)
	if err != nil {
		return nil, err
	}
	s.notify.tags(ctx, userTag(p.name), userTag(req.Name))
	return oapi.Follow200JSONResponse{Status: st}, nil
}

func (s *server) Unfollow(ctx context.Context, req oapi.UnfollowRequestObject) (oapi.UnfollowResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.Unfollow401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	id, _, err := s.store.userRef(ctx, req.Name)
	if errors.Is(err, errNotFound) {
		return oapi.Unfollow404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.store.unfollow(ctx, p.id, id); err != nil {
		return nil, err
	}
	s.notify.tags(ctx, userTag(p.name), userTag(req.Name))
	return oapi.Unfollow204Response{}, nil
}

// ---- 投稿 ----

func (s *server) ListUserPosts(ctx context.Context, req oapi.ListUserPostsRequestObject) (oapi.ListUserPostsResponseObject, error) {
	limit, before, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.ListUserPosts400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	viewer := viewerID(ctx)
	prof, err := s.store.profile(ctx, viewer, req.Name)
	if errors.Is(err, errNotFound) {
		return oapi.ListUserPosts404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	// 鍵アカウントがあること自体はプロフィールで誰でも分かるので、404 で隠さず 403（day23 のステップ3と同じ考え方）
	if !prof.CanSeePosts {
		return oapi.ListUserPosts403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("鍵アカウントです。フォローが承認されると見られます")}, nil
	}
	id, _, err := s.store.userRef(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	posts, err := s.store.userPosts(ctx, viewer, id, limit, before)
	if err != nil {
		return nil, err
	}
	items, next := nextCursor(posts, limit)
	return oapi.ListUserPosts200JSONResponse{Items: items, NextCursor: next}, nil
}

func (s *server) GetTimeline(ctx context.Context, req oapi.GetTimelineRequestObject) (oapi.GetTimelineResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.GetTimeline401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	limit, before, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.GetTimeline400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	posts, err := s.store.timeline(ctx, p.id, limit, before)
	if err != nil {
		return nil, err
	}
	items, next := nextCursor(posts, limit)
	return oapi.GetTimeline200JSONResponse{Items: items, NextCursor: next}, nil
}

func (s *server) CreatePost(ctx context.Context, req oapi.CreatePostRequestObject) (oapi.CreatePostResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.CreatePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	// 載せる前に判定する（day28 ステップ2）。AI を呼べない時は、判定せずに載せて unchecked で残す（ステップ4）
	mod := moderationRecord{verdict: "unchecked"}
	if s.ai != nil {
		m, err := s.ai.moderate(ctx, req.Body.Body)
		switch {
		case err != nil:
			slog.WarnContext(ctx, "判定せずに載せます", "err", err)
		case m.Verdict == oapi.Block:
			slog.InfoContext(ctx, "moderation block", "categories", m.Categories)
			detail := m.Reason
			return oapi.CreatePost422ApplicationProblemPlusJSONResponse(problem(422, "Unprocessable Content", detail)), nil
		default:
			mod = moderationRecord{verdict: string(m.Verdict), categories: m.Categories, reason: m.Reason, model: s.ai.model}
		}
	}
	post, err := s.store.createPost(ctx, p.id, req.Body.Body, mod)
	if err != nil {
		return nil, err
	}
	s.notify.tags(ctx, userTag(p.name), postsTag(p.name))
	return oapi.CreatePost201JSONResponse(post), nil
}

// ---- AI（day28） ----

func aiUnavailable(detail string) oapi.AIUnavailableApplicationProblemPlusJSONResponse {
	return oapi.AIUnavailableApplicationProblemPlusJSONResponse(problem(503, "Service Unavailable", detail))
}

func (s *server) SummarizeTimeline(ctx context.Context, req oapi.SummarizeTimelineRequestObject) (oapi.SummarizeTimelineResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.SummarizeTimeline401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	if s.ai == nil {
		return oapi.SummarizeTimeline503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("AI の機能は使えません")}, nil
	}
	posts, err := s.store.timeline(ctx, p.id, 30, nil)
	if err != nil {
		return nil, err
	}
	question := ""
	if req.Body.Question != nil {
		question = *req.Body.Question
	}
	search := func(ctx context.Context, query, author string) ([]oapi.Post, error) {
		return s.store.searchPosts(ctx, p.id, query, author, 20)
	}
	sum, err := s.ai.summarize(ctx, posts, question, search)
	if errors.Is(err, errAIUnavailable) {
		return oapi.SummarizeTimeline503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("いま要約できません。時間をおいてやり直してください")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.SummarizeTimeline200JSONResponse(sum), nil
}

func (s *server) Moderate(ctx context.Context, req oapi.ModerateRequestObject) (oapi.ModerateResponseObject, error) {
	if s.ai == nil {
		return oapi.Moderate503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("AI の機能は使えません")}, nil
	}
	m, err := s.ai.moderate(ctx, req.Body.Body)
	if err != nil {
		return oapi.Moderate503ApplicationProblemPlusJSONResponse{AIUnavailableApplicationProblemPlusJSONResponse: aiUnavailable("いま判定できません。時間をおいてやり直してください")}, nil
	}
	return oapi.Moderate200JSONResponse(m), nil
}

func (s *server) GetPost(ctx context.Context, req oapi.GetPostRequestObject) (oapi.GetPostResponseObject, error) {
	post, err := s.store.getPost(ctx, viewerID(ctx), req.PostId)
	if errors.Is(err, errNotFound) {
		// 鍵アカウントの投稿は id だけでは「ある」ことも教えない（一覧と違い、id は推測・転送で手に入りうる）
		return oapi.GetPost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.GetPost200JSONResponse(post), nil
}

func (s *server) DeletePost(ctx context.Context, req oapi.DeletePostRequestObject) (oapi.DeletePostResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.DeletePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	author, err := s.store.postAuthor(ctx, &p.id, req.PostId)
	if errors.Is(err, errNotFound) {
		return oapi.DeletePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	if author != p.id {
		return oapi.DeletePost403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("自分の投稿だけ消せます")}, nil
	}
	if err := s.store.deletePost(ctx, req.PostId); err != nil {
		return nil, err
	}
	s.notify.tags(ctx, userTag(p.name), postsTag(p.name))
	return oapi.DeletePost204Response{}, nil
}

func (s *server) LikePost(ctx context.Context, req oapi.LikePostRequestObject) (oapi.LikePostResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.LikePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	author, err := s.store.like(ctx, p.id, req.PostId, true)
	if errors.Is(err, errNotFound) {
		return oapi.LikePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	s.notify.tags(ctx, postsTag(author))
	return oapi.LikePost204Response{}, nil
}

func (s *server) UnlikePost(ctx context.Context, req oapi.UnlikePostRequestObject) (oapi.UnlikePostResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.UnlikePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	author, err := s.store.like(ctx, p.id, req.PostId, false)
	if errors.Is(err, errNotFound) {
		return oapi.UnlikePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	s.notify.tags(ctx, postsTag(author))
	return oapi.UnlikePost204Response{}, nil
}

// ---- ページング ----

// page は、件数と「この id より古いもの」を読む。カーソルは前のページの最後の投稿の id（UUIDv7 なので id の順 = 時刻の順）
func page(limit *int, cursor *string) (int, *uuid.UUID, error) {
	n := defaultLimit
	if limit != nil {
		n = *limit
	}
	if cursor == nil {
		return n, nil, nil
	}
	id, err := uuid.Parse(*cursor)
	if err != nil {
		return 0, nil, errors.New("前のページの nextCursor をそのまま渡してください")
	}
	return n, &id, nil
}

// nextCursor は、limit+1 件読んで、余りがあれば次のページがあるとみなす
func nextCursor(items []oapi.Post, limit int) ([]oapi.Post, *string) {
	if len(items) <= limit {
		return items, nil
	}
	items = items[:limit]
	c := items[limit-1].Id.String()
	return items, &c
}

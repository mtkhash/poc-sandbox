package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"board-api/oapi"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const defaultLimit = 20 // 仕様の Limit の default。生成したコードも検証のミドルウェアも、既定値を入れてくれない

// server は生成した StrictServerInterface を満たす。返せるのは、仕様に書いた状態コードの型だけ。
type server struct {
	store *store
	cfg   authConfig
	gh    githubConfig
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
	errs := []oapi.FieldError{{Field: field, Message: message}}
	return oapi.BadRequestApplicationProblemPlusJSONResponse{Type: "about:blank", Title: "Bad Request", Status: 400, Detail: &detail, Errors: &errs}
}

// errNoPrincipal は、security のある操作なのに「誰か」が付いていない時（仕様の security の書き忘れなど）。
// 検証のミドルウェアで止まるはずだが、ハンドラーでも確かめ、書き忘れても素通りさせない
var errNoPrincipal = errors.New("ログインしていません")

func mustPrincipal(ctx context.Context) (principal, error) {
	p, ok := principalFrom(ctx)
	if !ok {
		return principal{}, errNoPrincipal
	}
	return p, nil
}

// canModify は、持ち主か（adminOK なら管理者も）
func canModify(p principal, author uuid.UUID, adminOK bool) bool {
	return p.id == author || (adminOK && p.isAdmin())
}

// ---- 登録・ログイン ----

func (s *server) CreateUser(ctx context.Context, req oapi.CreateUserRequestObject) (oapi.CreateUserResponseObject, error) {
	hash, err := hashPassword(req.Body.Password)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		// 仕様の maxLength は文字の数（64）。絵文字などは1文字4バイトなので、64文字でも bcrypt の72バイトを超える
		return oapi.CreateUser400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("password", "UTF-8 で72バイト以内にしてください")}, nil
	}
	if err != nil {
		return nil, err
	}
	u, err := s.store.createUser(ctx, req.Body.Name, hash)
	if errors.Is(err, errNameTaken) {
		return oapi.CreateUser409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: oapi.ConflictApplicationProblemPlusJSONResponse(problem(409, "Conflict", "その名前はもう使われています"))}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.CreateUser201JSONResponse(u), nil
}

func (s *server) CreateSession(ctx context.Context, req oapi.CreateSessionRequestObject) (oapi.CreateSessionResponseObject, error) {
	u, ok, err := checkPassword(ctx, s.store, req.Body.Name, req.Body.Password)
	if err != nil {
		return nil, err
	}
	if !ok {
		return oapi.CreateSession401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("名前かパスワードが違います")}, nil
	}
	token, hash := newToken()
	if err := s.store.createSession(ctx, hash, u.Id, time.Now().Add(s.cfg.sessionTTL)); err != nil {
		return nil, err
	}
	cookie := sessionCookieFor(s.cfg, token, int(s.cfg.sessionTTL.Seconds()))
	return oapi.CreateSession204Response{Headers: oapi.CreateSession204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (s *server) DeleteSession(ctx context.Context, _ oapi.DeleteSessionRequestObject) (oapi.DeleteSessionResponseObject, error) {
	if h, ok := ctx.Value(sessionHashKey).([]byte); ok {
		if err := s.store.deleteSession(ctx, h); err != nil {
			return nil, err
		}
	}
	cookie := sessionCookieFor(s.cfg, "", -1) // Max-Age=0 でブラウザから消す
	return oapi.DeleteSession204Response{Headers: oapi.DeleteSession204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (s *server) tokenPair(u oapi.User, refresh string) (oapi.TokenPair, error) {
	access, err := issueAccessToken(s.cfg, u)
	if err != nil {
		return oapi.TokenPair{}, err
	}
	return oapi.TokenPair{AccessToken: access, RefreshToken: refresh, TokenType: oapi.Bearer, ExpiresIn: int(s.cfg.accessTTL.Seconds())}, nil
}

func (s *server) CreateToken(ctx context.Context, req oapi.CreateTokenRequestObject) (oapi.CreateTokenResponseObject, error) {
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
	pair, err := s.tokenPair(u, refresh)
	if err != nil {
		return nil, err
	}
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
	pair, err := s.tokenPair(u, refresh)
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

func (s *server) GetMe(ctx context.Context, _ oapi.GetMeRequestObject) (oapi.GetMeResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.GetMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	u, err := s.store.userByID(ctx, p.id)
	if errors.Is(err, errNotFound) {
		return oapi.GetMe401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("利用者がいません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.GetMe200JSONResponse(u), nil
}

// ---- ページング（day14 と同じ） ----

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

func nextCursor[T any](items []T, limit int, id func(T) uuid.UUID) ([]T, *string) {
	if len(items) <= limit {
		return items, nil
	}
	items = items[:limit]
	c := id(items[limit-1]).String()
	return items, &c
}

// ---- 投稿 ----

func (s *server) ListPosts(ctx context.Context, req oapi.ListPostsRequestObject) (oapi.ListPostsResponseObject, error) {
	limit, after, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.ListPosts400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	posts, err := s.store.listPosts(ctx, limit+1, after)
	if err != nil {
		return nil, err
	}
	items, next := nextCursor(posts, limit, func(p oapi.Post) uuid.UUID { return p.Id })
	return oapi.ListPosts200JSONResponse{Items: items, NextCursor: next}, nil
}

func (s *server) CreatePost(ctx context.Context, req oapi.CreatePostRequestObject) (oapi.CreatePostResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.CreatePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	post, err := s.store.createPost(ctx, p.id, *req.Body)
	if err != nil {
		return nil, err
	}
	loc := fmt.Sprintf("/posts/%s", post.Id)
	return oapi.CreatePost201JSONResponse{Body: post, Headers: oapi.CreatePost201ResponseHeaders{Location: &loc}}, nil
}

func (s *server) GetPost(ctx context.Context, req oapi.GetPostRequestObject) (oapi.GetPostResponseObject, error) {
	p, err := s.store.getPost(ctx, req.PostId)
	if errors.Is(err, errNotFound) {
		return oapi.GetPost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.GetPost200JSONResponse(p), nil
}

// 認可: 投稿を直せるのは書いた本人だけ（管理者でも他人の文章は書き換えない）。
// 他人の投稿は 403。投稿は誰でも読めるので、404 にして「ある」ことを隠す意味がない
func (s *server) UpdatePost(ctx context.Context, req oapi.UpdatePostRequestObject) (oapi.UpdatePostResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.UpdatePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	author, err := s.store.postAuthor(ctx, req.PostId)
	if errors.Is(err, errNotFound) {
		return oapi.UpdatePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	if !canModify(p, author, false) {
		return oapi.UpdatePost403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("自分の投稿だけを直せます")}, nil
	}
	post, err := s.store.updatePost(ctx, req.PostId, *req.Body)
	if errors.Is(err, errNotFound) {
		return oapi.UpdatePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.UpdatePost200JSONResponse(post), nil
}

// 認可: 投稿を消せるのは書いた本人か管理者
func (s *server) DeletePost(ctx context.Context, req oapi.DeletePostRequestObject) (oapi.DeletePostResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.DeletePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	author, err := s.store.postAuthor(ctx, req.PostId)
	if errors.Is(err, errNotFound) {
		return oapi.DeletePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	if !canModify(p, author, true) {
		return oapi.DeletePost403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("自分の投稿だけを消せます")}, nil
	}
	err = s.store.deletePost(ctx, req.PostId)
	if errors.Is(err, errNotFound) {
		return oapi.DeletePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.DeletePost204Response{}, nil
}

// ---- コメント ----

func (s *server) ListComments(ctx context.Context, req oapi.ListCommentsRequestObject) (oapi.ListCommentsResponseObject, error) {
	limit, after, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.ListComments400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	comments, err := s.store.listComments(ctx, req.PostId, limit+1, after)
	if errors.Is(err, errNotFound) {
		return oapi.ListComments404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	items, next := nextCursor(comments, limit, func(c oapi.Comment) uuid.UUID { return c.Id })
	return oapi.ListComments200JSONResponse{Items: items, NextCursor: next}, nil
}

func (s *server) CreateComment(ctx context.Context, req oapi.CreateCommentRequestObject) (oapi.CreateCommentResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.CreateComment401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	c, err := s.store.createComment(ctx, req.PostId, p.id, *req.Body)
	if errors.Is(err, errNotFound) {
		return oapi.CreateComment404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	loc := fmt.Sprintf("/posts/%s/comments/%s", c.PostId, c.Id)
	return oapi.CreateComment201JSONResponse{Body: c, Headers: oapi.CreateComment201ResponseHeaders{Location: &loc}}, nil
}

// 認可: コメントを消せるのは書いた本人か管理者
func (s *server) DeleteComment(ctx context.Context, req oapi.DeleteCommentRequestObject) (oapi.DeleteCommentResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.DeleteComment401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	author, err := s.store.commentAuthor(ctx, req.PostId, req.CommentId)
	if errors.Is(err, errNotFound) {
		return oapi.DeleteComment404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("コメントが見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	if !canModify(p, author, true) {
		return oapi.DeleteComment403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("自分のコメントだけを消せます")}, nil
	}
	err = s.store.deleteComment(ctx, req.PostId, req.CommentId)
	if errors.Is(err, errNotFound) {
		return oapi.DeleteComment404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("コメントが見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.DeleteComment204Response{}, nil
}

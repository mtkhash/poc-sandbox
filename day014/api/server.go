package main

import (
	"context"
	"errors"
	"fmt"

	"board-api/oapi"

	"github.com/google/uuid"
)

const defaultLimit = 20 // 仕様の Limit の default。生成したコードも検証のミドルウェアも、既定値を入れてくれない

// server は生成した StrictServerInterface を満たす。返せるのは、仕様に書いた状態コードの型だけ。
type server struct {
	store *store
}

// コンパイルの時に、仕様の8つの操作をすべて実装しているかを確かめる
var _ oapi.StrictServerInterface = (*server)(nil)

func notFound(detail string) oapi.NotFoundApplicationProblemPlusJSONResponse {
	return oapi.NotFoundApplicationProblemPlusJSONResponse{Type: "about:blank", Title: "Not Found", Status: 404, Detail: &detail}
}

func badRequest(field, message string) oapi.BadRequestApplicationProblemPlusJSONResponse {
	detail := "リクエストが仕様に合いません"
	errs := []oapi.FieldError{{Field: field, Message: message}}
	return oapi.BadRequestApplicationProblemPlusJSONResponse{Type: "about:blank", Title: "Bad Request", Status: 400, Detail: &detail, Errors: &errs}
}

// page は limit と cursor を読む。cursor は仕様では「文字列」としか書いていないので、
// UUIDかどうかは検証のミドルウェアでは確かめられず、ここで確かめる。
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

// nextCursor は、1件多く取ってきた結果から、次のページがあるかを決める。
// limit+1 件あれば次のページがあり、limit 件目のIDが次の cursor になる。
func nextCursor[T any](items []T, limit int, id func(T) uuid.UUID) ([]T, *string) {
	if len(items) <= limit {
		return items, nil
	}
	items = items[:limit]
	c := id(items[limit-1]).String()
	return items, &c
}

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
	p, err := s.store.createPost(ctx, *req.Body)
	if err != nil {
		return nil, err
	}
	loc := fmt.Sprintf("/posts/%s", p.Id)
	return oapi.CreatePost201JSONResponse{Body: p, Headers: oapi.CreatePost201ResponseHeaders{Location: &loc}}, nil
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

func (s *server) UpdatePost(ctx context.Context, req oapi.UpdatePostRequestObject) (oapi.UpdatePostResponseObject, error) {
	p, err := s.store.updatePost(ctx, req.PostId, *req.Body)
	if errors.Is(err, errNotFound) {
		return oapi.UpdatePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.UpdatePost200JSONResponse(p), nil
}

func (s *server) DeletePost(ctx context.Context, req oapi.DeletePostRequestObject) (oapi.DeletePostResponseObject, error) {
	err := s.store.deletePost(ctx, req.PostId)
	if errors.Is(err, errNotFound) {
		return oapi.DeletePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.DeletePost204Response{}, nil
}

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
	c, err := s.store.createComment(ctx, req.PostId, *req.Body)
	if errors.Is(err, errNotFound) {
		return oapi.CreateComment404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	loc := fmt.Sprintf("/posts/%s/comments/%s", c.PostId, c.Id)
	return oapi.CreateComment201JSONResponse{Body: c, Headers: oapi.CreateComment201ResponseHeaders{Location: &loc}}, nil
}

func (s *server) DeleteComment(ctx context.Context, req oapi.DeleteCommentRequestObject) (oapi.DeleteCommentResponseObject, error) {
	err := s.store.deleteComment(ctx, req.PostId, req.CommentId)
	if errors.Is(err, errNotFound) {
		return oapi.DeleteComment404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("コメントが見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.DeleteComment204Response{}, nil
}

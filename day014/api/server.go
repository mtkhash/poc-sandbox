package main

import (
	"context"
	"errors"

	"board-api/oapi"
)

var errNotImplemented = errors.New("not implemented")

// server は生成した StrictServerInterface を満たす。ステップ5でPostgreSQLにつなぐまでは、どれもエラーを返す。
type server struct{}

func newServer() *server { return &server{} }

// コンパイルの時に、仕様の8つの操作をすべて実装しているかを確かめる
var _ oapi.StrictServerInterface = (*server)(nil)

func (s *server) ListPosts(ctx context.Context, req oapi.ListPostsRequestObject) (oapi.ListPostsResponseObject, error) {
	return nil, errNotImplemented
}

func (s *server) CreatePost(ctx context.Context, req oapi.CreatePostRequestObject) (oapi.CreatePostResponseObject, error) {
	return nil, errNotImplemented
}

func (s *server) GetPost(ctx context.Context, req oapi.GetPostRequestObject) (oapi.GetPostResponseObject, error) {
	return nil, errNotImplemented
}

func (s *server) UpdatePost(ctx context.Context, req oapi.UpdatePostRequestObject) (oapi.UpdatePostResponseObject, error) {
	return nil, errNotImplemented
}

func (s *server) DeletePost(ctx context.Context, req oapi.DeletePostRequestObject) (oapi.DeletePostResponseObject, error) {
	return nil, errNotImplemented
}

func (s *server) ListComments(ctx context.Context, req oapi.ListCommentsRequestObject) (oapi.ListCommentsResponseObject, error) {
	return nil, errNotImplemented
}

func (s *server) CreateComment(ctx context.Context, req oapi.CreateCommentRequestObject) (oapi.CreateCommentResponseObject, error) {
	return nil, errNotImplemented
}

func (s *server) DeleteComment(ctx context.Context, req oapi.DeleteCommentRequestObject) (oapi.DeleteCommentResponseObject, error) {
	return nil, errNotImplemented
}

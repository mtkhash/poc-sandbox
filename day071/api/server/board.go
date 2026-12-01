package server

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"

	boardv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1"
	"github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1/boardv1connect"
	"github.com/mtkhash/poc-sandbox/day071/api/store"
)

// Board は DB につないだハンドラー（day71 ステップ2）。
// 1つの実装が、Connect・gRPC・gRPC-Web のどれで呼ばれても同じように答える（振り分けは connecthttp がする）。
type Board struct {
	boardv1connect.UnimplementedBoardServiceHandler
	Store *store.Store
	Hub   *Hub
}

var _ boardv1connect.BoardServiceHandler = (*Board)(nil)

func pageSize(n int32) int {
	if n == 0 {
		return 20
	}
	return int(n)
}

// toConnect は store のエラーを RPC のコードにする。それ以外は中身を外に出さない。
// connect-go v2 は *connect.Error 以外を Unknown にして文を送らないが、ログには残す
func toConnect(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, "not found")
	case errors.Is(err, store.ErrInvalid):
		return connect.NewError(connect.CodeInvalidArgument, "invalid value")
	}
	slog.ErrorContext(ctx, "internal error", "err", err)
	return connect.NewError(connect.CodeInternal, "internal error")
}

func (b *Board) ListPosts(ctx context.Context, req *boardv1.ListPostsRequest) (*boardv1.ListPostsResponse, error) {
	ps, next, err := b.Store.ListPosts(ctx, pageSize(req.GetPageSize()), req.GetPageToken())
	if err != nil {
		return nil, toConnect(ctx, err)
	}
	return &boardv1.ListPostsResponse{Posts: ps, NextPageToken: next}, nil
}

func (b *Board) GetPost(ctx context.Context, req *boardv1.GetPostRequest) (*boardv1.GetPostResponse, error) {
	p, err := b.Store.GetPost(ctx, req.GetId())
	if err != nil {
		return nil, toConnect(ctx, err)
	}
	return &boardv1.GetPostResponse{Post: p}, nil
}

func (b *Board) CreatePost(ctx context.Context, req *boardv1.CreatePostRequest) (*boardv1.CreatePostResponse, error) {
	p, err := b.Store.CreatePost(ctx, req.GetTitle(), req.GetBody(), req.GetAuthorName())
	if err != nil {
		return nil, toConnect(ctx, err)
	}
	b.Hub.Publish(p)
	return &boardv1.CreatePostResponse{Post: p}, nil
}

func (b *Board) UpdatePost(ctx context.Context, req *boardv1.UpdatePostRequest) (*boardv1.UpdatePostResponse, error) {
	// optional の欄は、生成した型でポインタ（*string）になる。送られなければ nil
	p, err := b.Store.UpdatePost(ctx, req.GetId(), req.Title, req.Body)
	if err != nil {
		return nil, toConnect(ctx, err)
	}
	return &boardv1.UpdatePostResponse{Post: p}, nil
}

func (b *Board) DeletePost(ctx context.Context, req *boardv1.DeletePostRequest) (*boardv1.DeletePostResponse, error) {
	if err := b.Store.DeletePost(ctx, req.GetId()); err != nil {
		return nil, toConnect(ctx, err)
	}
	return &boardv1.DeletePostResponse{}, nil
}

func (b *Board) ListComments(ctx context.Context, req *boardv1.ListCommentsRequest) (*boardv1.ListCommentsResponse, error) {
	cs, next, err := b.Store.ListComments(ctx, req.GetPostId(), pageSize(req.GetPageSize()), req.GetPageToken())
	if err != nil {
		return nil, toConnect(ctx, err)
	}
	return &boardv1.ListCommentsResponse{Comments: cs, NextPageToken: next}, nil
}

func (b *Board) CreateComment(ctx context.Context, req *boardv1.CreateCommentRequest) (*boardv1.CreateCommentResponse, error) {
	c, err := b.Store.CreateComment(ctx, req.GetPostId(), req.GetBody(), req.GetAuthorName())
	if err != nil {
		return nil, toConnect(ctx, err)
	}
	return &boardv1.CreateCommentResponse{Comment: c}, nil
}

func (b *Board) DeleteComment(ctx context.Context, req *boardv1.DeleteCommentRequest) (*boardv1.DeleteCommentResponse, error) {
	if err := b.Store.DeleteComment(ctx, req.GetPostId(), req.GetId()); err != nil {
		return nil, toConnect(ctx, err)
	}
	return &boardv1.DeleteCommentResponse{}, nil
}

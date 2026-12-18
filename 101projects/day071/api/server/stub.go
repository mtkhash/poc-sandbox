package server

import (
	"context"
	"sync"

	"google.golang.org/protobuf/proto"

	boardv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1"
	"github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1/boardv1connect"
)

// Stub は DB なしの仮のハンドラー（day71 ステップ1）。届いたメッセージを覚えて、そのまま返す。
// スキーマ（と検証のインターセプター）だけで、どの決まりが守れるかを見るためのもの。
type Stub struct {
	boardv1connect.UnimplementedBoardServiceHandler
	mu   sync.Mutex
	Last proto.Message
}

func (s *Stub) keep(m proto.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Last = proto.Clone(m)
}

func (s *Stub) GetPost(_ context.Context, req *boardv1.GetPostRequest) (*boardv1.GetPostResponse, error) {
	s.keep(req)
	return &boardv1.GetPostResponse{Post: &boardv1.Post{Id: req.GetId()}}, nil
}

func (s *Stub) CreatePost(_ context.Context, req *boardv1.CreatePostRequest) (*boardv1.CreatePostResponse, error) {
	s.keep(req)
	return &boardv1.CreatePostResponse{Post: &boardv1.Post{Title: req.GetTitle(), Body: req.GetBody(), AuthorName: req.GetAuthorName()}}, nil
}

func (s *Stub) UpdatePost(_ context.Context, req *boardv1.UpdatePostRequest) (*boardv1.UpdatePostResponse, error) {
	s.keep(req)
	return &boardv1.UpdatePostResponse{Post: &boardv1.Post{Id: req.GetId(), Title: req.GetTitle(), Body: req.GetBody()}}, nil
}

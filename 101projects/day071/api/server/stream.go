package server

import (
	"context"
	"errors"
	"io"
	"sync"

	boardv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1"
	"github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1/boardv1connect"
)

// Hub は、作られた投稿を WatchPosts の受け口に配る（day71 ステップ3。1台の中だけ。day56 の Hub と同じ）
type Hub struct {
	mu   sync.Mutex
	subs map[chan *boardv1.Post]struct{}
}

func (h *Hub) Subscribe() (chan *boardv1.Post, func()) {
	ch := make(chan *boardv1.Post, 64)
	h.mu.Lock()
	if h.subs == nil {
		h.subs = map[chan *boardv1.Post]struct{}{}
	}
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

func (h *Hub) Publish(p *boardv1.Post) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- p:
		default: // 詰まった受け口には落とす（出し直しは after_id で）
		}
	}
}

// WatchPosts は、先に受け口を作ってから after_id より後を DB から出し直し、その後は Hub から流す。
// 出し直しと受け口の両方に来た分は、送った最大の id 以下を捨てる（UUIDv7 は時刻順。day56 と同じ考え）
func (b *Board) WatchPosts(ctx context.Context, req *boardv1.WatchPostsRequest, stream boardv1connect.BoardServiceWatchPostsServerStream) error {
	ch, cancel := b.Hub.Subscribe()
	defer cancel()
	last := req.GetAfterId()
	if last != "" {
		ps, err := b.Store.PostsAfter(ctx, last, 100)
		if err != nil {
			return toConnect(ctx, err)
		}
		for _, p := range ps {
			if err := stream.Send(&boardv1.WatchPostsResponse{Post: p}); err != nil {
				return err
			}
			last = p.Id
		}
	}
	// 何も送らないまま待つと、クライアントは応答のヘッダーも受け取れないので、先に流す
	if err := stream.SendHeaders(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case p := <-ch:
			if last != "" && p.Id <= last {
				continue
			}
			if err := stream.Send(&boardv1.WatchPostsResponse{Post: p}); err != nil {
				return err
			}
			last = p.Id
		}
	}
}

func (b *Board) ImportPosts(ctx context.Context, stream boardv1connect.BoardServiceImportPostsServerStream) (*boardv1.ImportPostsResponse, error) {
	var n int32
	for {
		req, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			return &boardv1.ImportPostsResponse{Created: n}, nil
		}
		if err != nil {
			return nil, err
		}
		p := req.GetPost()
		post, err := b.Store.CreatePost(ctx, p.GetTitle(), p.GetBody(), p.GetAuthorName())
		if err != nil {
			return nil, toConnect(ctx, err)
		}
		b.Hub.Publish(post)
		n++
	}
}

func (b *Board) CommentStream(ctx context.Context, stream boardv1connect.BoardServiceCommentStreamServerStream) error {
	for {
		req, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		c := req.GetComment()
		saved, err := b.Store.CreateComment(ctx, c.GetPostId(), c.GetBody(), c.GetAuthorName())
		if err != nil {
			return toConnect(ctx, err)
		}
		if err := stream.Send(&boardv1.CommentStreamResponse{Comment: saved}); err != nil {
			return err
		}
	}
}

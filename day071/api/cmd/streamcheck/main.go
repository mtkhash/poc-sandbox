// streamcheck は、3つの形（サーバー・クライアント・双方向のストリーム）を、
// HTTP/1.1 だけ・h2c × Connect・gRPC・gRPC-Web で呼び、動くかを表にする（day71 ステップ3）。
// 双方向は「1通送って、閉じる前に1通受ける」を2回して、送りながら受けられるか（全二重）を見る。
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	boardv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1"
	"github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1/boardv1connect"
)

const base = "http://127.0.0.1:8071"

func httpClient(h2c bool) *http.Client {
	p := new(http.Protocols)
	if h2c {
		p.SetUnencryptedHTTP2(true)
	} else {
		p.SetHTTP1(true)
	}
	return &http.Client{Transport: &http.Transport{Protocols: p}}
}

func client(h2c bool, proto string) boardv1connect.BoardServiceClient {
	var opts []connecthttp.Option
	switch proto {
	case "grpc":
		opts = append(opts, connecthttp.WithGRPC())
	case "grpcweb":
		opts = append(opts, connecthttp.WithGRPCWeb())
	}
	return boardv1connect.NewBoardServiceClient(connect.NewClient(connecthttp.NewTransport(httpClient(h2c), base, opts...)))
}

func newPost(tag string) *boardv1.CreatePostRequest {
	return &boardv1.CreatePostRequest{Title: "stream " + tag, Body: "本文", AuthorName: "streamcheck"}
}

func serverStream(ctx context.Context, c boardv1connect.BoardServiceClient, tag string) error {
	s, err := c.WatchPosts(ctx, &boardv1.WatchPostsRequest{})
	if err != nil {
		return err
	}
	defer s.Close()
	time.Sleep(100 * time.Millisecond) // 受け口ができるのを待つ
	// 別の接続（h2c の Connect）で投稿を作る
	if _, err := client(true, "connect").CreatePost(ctx, newPost(tag)); err != nil {
		return fmt.Errorf("create: %w", err)
	}
	res, err := s.Receive()
	if err != nil {
		return err
	}
	if res.GetPost().GetTitle() != "stream "+tag {
		return fmt.Errorf("got %q", res.GetPost().GetTitle())
	}
	return nil
}

func clientStream(ctx context.Context, c boardv1connect.BoardServiceClient, tag string) error {
	s, err := c.ImportPosts(ctx)
	if err != nil {
		return err
	}
	for i := range 3 {
		if err := s.Send(&boardv1.ImportPostsRequest{Post: newPost(fmt.Sprintf("%s-%d", tag, i))}); err != nil {
			return err
		}
	}
	res, err := s.CloseAndReceive()
	if err != nil {
		return err
	}
	if res.GetCreated() != 3 {
		return fmt.Errorf("created %d", res.GetCreated())
	}
	return nil
}

func bidi(ctx context.Context, c boardv1connect.BoardServiceClient, postID string) error {
	s, err := c.CommentStream(ctx)
	if err != nil {
		return err
	}
	defer s.Close()
	for i := range 2 {
		if err := s.Send(&boardv1.CommentStreamRequest{Comment: &boardv1.CreateCommentRequest{PostId: postID, Body: fmt.Sprintf("bidi %d", i), AuthorName: "streamcheck"}}); err != nil {
			return fmt.Errorf("send %d: %w", i, err)
		}
		res, err := s.Receive()
		if err != nil {
			return fmt.Errorf("receive %d: %w", i, err)
		}
		if res.GetComment().GetBody() != fmt.Sprintf("bidi %d", i) {
			return fmt.Errorf("got %q", res.GetComment().GetBody())
		}
	}
	return s.CloseSend()
}

func short(err error) string {
	if err == nil {
		return "動いた"
	}
	s := err.Error()
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(s, "deadline") {
		s = "3秒で終わらず: " + s
	}
	return strings.ReplaceAll(s, "|", "/")
}

func main() {
	ctx := context.Background()
	lp, err := client(true, "connect").ListPosts(ctx, &boardv1.ListPostsRequest{PageSize: 1})
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	postID := lp.GetPosts()[0].GetId()
	fmt.Println("| 接続 | 話し方 | 単発 | サーバー | クライアント | 双方向 |")
	fmt.Println("|---|---|---|---|---|---|")
	for _, h2c := range []bool{false, true} {
		for _, proto := range []string{"connect", "grpc", "grpcweb"} {
			c := client(h2c, proto)
			conn := "HTTP/1.1"
			if h2c {
				conn = "h2c"
			}
			tag := conn + "-" + proto
			run := func(f func(context.Context) error) string {
				ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
				defer cancel()
				return short(f(ctx))
			}
			u := run(func(ctx context.Context) error {
				_, err := c.GetPost(ctx, &boardv1.GetPostRequest{Id: postID})
				return err
			})
			ss := run(func(ctx context.Context) error { return serverStream(ctx, c, tag) })
			cs := run(func(ctx context.Context) error { return clientStream(ctx, c, tag) })
			bd := run(func(ctx context.Context) error { return bidi(ctx, c, postID) })
			fmt.Printf("| %s | %s | %s | %s | %s | %s |\n", conn, proto, u, ss, cs, bd)
		}
	}
}

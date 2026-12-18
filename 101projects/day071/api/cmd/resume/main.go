// resume は、WatchPosts の途中でサーバーを止め、止まっている間に DB へ投稿を2件入れ、
// 起こし直した後に何が届くかを見る（day71 ステップ3）。サーバーは引数のバイナリを PORT=8072 で子プロセスとして動かす。
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jackc/pgx/v5"

	boardv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1"
	"github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1/boardv1connect"
)

const base = "http://127.0.0.1:8072"

func start(bin string) *exec.Cmd {
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "PORT=8072")
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	for range 50 {
		if _, err := http.Get(base); err == nil {
			return cmd
		}
		time.Sleep(100 * time.Millisecond)
	}
	panic("server did not start")
}

// collect は stream から d の間に届いた投稿の題を集める
func collect(s boardv1connect.BoardServiceWatchPostsClientStream, d time.Duration) ([]string, error) {
	type r struct {
		t   string
		err error
	}
	ch := make(chan r)
	go func() {
		for {
			res, err := s.Receive()
			if err != nil {
				ch <- r{err: err}
				return
			}
			ch <- r{t: res.GetPost().GetTitle()}
		}
	}()
	var got []string
	timeout := time.After(d)
	for {
		select {
		case x := <-ch:
			if x.err != nil {
				return got, x.err
			}
			got = append(got, x.t)
		case <-timeout:
			return got, nil
		}
	}
}

func main() {
	bin := os.Args[1]
	ctx := context.Background()
	h2c := new(http.Protocols)
	h2c.SetUnencryptedHTTP2(true)
	c := boardv1connect.NewBoardServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: &http.Transport{Protocols: h2c}}, base)))
	db, err := pgx.Connect(ctx, "postgres://app:app@127.0.0.1:5471/board")
	if err != nil {
		panic(err)
	}

	srv := start(bin)
	s, err := c.WatchPosts(ctx, &boardv1.WatchPostsRequest{})
	if err != nil {
		panic(err)
	}
	time.Sleep(100 * time.Millisecond)
	a, err := c.CreatePost(ctx, &boardv1.CreatePostRequest{Title: "resume A", Body: "本文", AuthorName: "resume"})
	if err != nil {
		panic(err)
	}
	got, err := collect(s, 300*time.Millisecond)
	fmt.Printf("1. 止める前: 届いた %v（err=%v）\n", got, err)
	last := a.GetPost().GetId()

	// 止める（SIGTERM。main.go に止まる時の後始末はない）
	t0 := time.Now()
	_ = srv.Process.Signal(syscall.SIGTERM)
	_ = srv.Wait()
	got, err = collect(s, 2*time.Second)
	fmt.Printf("2. 止めた後の Receive: 届いた %v、err=%v（code=%v、%.0fms）\n", got, err, connect.CodeOf(err), float64(time.Since(t0).Microseconds())/1000)
	_, err2 := s.Receive()
	fmt.Printf("   もう一度 Receive: err=%v\n", err2)

	// 止まっている間に2件（DB に直接）
	for _, t := range []string{"resume B（止まっている間）", "resume C（止まっている間）"} {
		if _, err := db.Exec(ctx, `INSERT INTO posts (title, body, author_name) VALUES ($1, '本文', 'resume')`, t); err != nil {
			panic(err)
		}
	}
	srv = start(bin)
	defer func() { _ = srv.Process.Signal(syscall.SIGTERM); _ = srv.Wait() }()

	// 3. 前のストリームをそのまま読む
	got, err = collect(s, 500*time.Millisecond)
	fmt.Printf("3. 起こし直した後、前のストリーム: 届いた %v、err=%v\n", got, err)

	// 4. after_id なしで張り直す
	s2, _ := c.WatchPosts(ctx, &boardv1.WatchPostsRequest{})
	got, err = collect(s2, 500*time.Millisecond)
	fmt.Printf("4. after_id なしで張り直す: 届いた %v（err=%v）\n", got, err)
	s2.Close()

	// 5. after_id（最後に受けた A の id）で張り直す
	s3, _ := c.WatchPosts(ctx, &boardv1.WatchPostsRequest{AfterId: last})
	time.Sleep(100 * time.Millisecond)
	_, _ = c.CreatePost(ctx, &boardv1.CreatePostRequest{Title: "resume D（張り直した後）", Body: "本文", AuthorName: "resume"})
	got, err = collect(s3, 500*time.Millisecond)
	fmt.Printf("5. after_id=A で張り直す: 届いた %v（err=%v）\n", got, err)
	s3.Close()
}

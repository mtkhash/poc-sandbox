package svc

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
)

// MountRPC は、REST と同じ mux（同じポート）に Connect のハンドラーを足す。
// 1つのハンドラーが Connect・gRPC・gRPC-Web のどれでも受ける（day71。day79 ステップ6）
// connect の既定では、呼び手が gzip を受けると言えば（connect の client は既定で言う）、小さな応答も gzip にする。
// RPC_COMPRESS_MIN_BYTES（例 1024）で、それより小さい応答は圧縮しない（day79 ステップ6）
func MountRPC(mux *http.ServeMux, register func(*connect.Server)) {
	srv := connect.NewServer()
	register(srv)
	var opts []connecthttp.Option
	if n, err := strconv.Atoi(os.Getenv("RPC_COMPRESS_MIN_BYTES")); err == nil {
		opts = append(opts, connecthttp.WithCompressMinBytes(n))
	}
	connecthttp.Mount(mux, srv, opts...)
}

// SetRPCApp は、gRPC の応答のヘッダー（metadata）に、REST と同じ Server-Timing の app を載せる（day79 ステップ6）。
// 呼ぶ側の order が、呼び出しの時間から引いてホップの正味を出すため
func SetRPCApp(ctx context.Context, d time.Duration) {
	if info, ok := connect.CallInfoForServerContext(ctx); ok {
		info.ResponseHeader().Set("Server-Timing", fmt.Sprintf("app;dur=%.3f", float64(d.Microseconds())/1000))
	}
}

// RPCApp は、呼んだ後の CallInfo から相手の app の時間を取り出す（なければ -1）。
func RPCApp(info *connect.CallInfo) time.Duration {
	h := http.Header{}
	h.Set("Server-Timing", info.ResponseHeader().Get("Server-Timing"))
	return AppDur(h)
}

// RPCClient は、TLS なしの HTTP/2（h2c、前置きで HTTP/2 と決めて話す）で gRPC を話す connect の client を作る。
// http.Transport は1つを使い回す（1本の接続に要求を並べる）
func RPCClient(baseURL string, rt http.RoundTripper) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: rt}, baseURL, connecthttp.WithGRPC()))
}

// H2CTransport は、http:// の宛先に HTTP/2 の平文だけで話す Transport。
func H2CTransport() *http.Transport {
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	return &http.Transport{Protocols: p}
}

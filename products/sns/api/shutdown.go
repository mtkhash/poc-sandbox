package main

// 止める時に、処理中の要求を終えてから終わる（day59 ステップ2）。
// Docker は止める時に SIGTERM を送り、stop_grace_period（既定 10 秒）待っても終わらなければ SIGKILL する。
// 何もしないと Go は SIGTERM ですぐ終わり（終了コード 143）、処理中の要求は応答の途中で切れる（day59 ステップ1）

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

// serve は addr で待ち受け、SIGTERM・SIGINT で止める。
// LAB_SHUTDOWN（実験用）: kill = 今までどおりすぐ終わる、plain = Shutdown だけ（長い接続は閉じない）、空 = 長い接続も閉じる。
// SHUTDOWN_DRAIN の間は readiness（GET /readyz）を 503 にしたまま受け続け、LB が外すのを待つ。SHUTDOWN_TIMEOUT を過ぎたら諦めて閉じる
func serve(addr string, handler http.Handler, closeStreams func() int) error {
	mode := os.Getenv("LAB_SHUTDOWN")
	drain := durationEnv("SHUTDOWN_DRAIN", 0)
	timeout := durationEnv("SHUTDOWN_TIMEOUT", 25*time.Second)
	var stopping atomic.Bool
	mux := http.NewServeMux()
	// 仕様（openapi.yaml）の外の口なので、検証のミドルウェアより外に置く。LB・オーケストレーターが「振ってよいか」を聞く
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if stopping.Load() {
			http.Error(w, "stopping", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
	mux.Handle("/", handler)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if mode == "" && closeStreams != nil {
		// Shutdown は待ち受けを閉じた後に、これを別の goroutine で呼ぶ。SSE は返さない要求なので、閉じさせないと Shutdown が期限まで待つ
		srv.RegisterOnShutdown(func() { slog.Info("長い接続を閉じました", "streams", closeStreams()) })
	}
	if mode == "kill" {
		slog.Warn("実験用: SIGTERM ですぐ終わります（LAB_SHUTDOWN=kill）")
		return srv.ListenAndServe()
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	slog.Info("listening", "addr", addr, "shutdown", mode, "drain", drain, "timeout", timeout)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	stop() // 2回目の SIGTERM・Ctrl-C は既定どおりすぐ終わらせる
	start := time.Now()
	stopping.Store(true)
	slog.Info("止め始めました", "drain", drain)
	time.Sleep(drain)
	sctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err = srv.Shutdown(sctx)
	slog.Info("処理中を待ち終えました", "took", time.Since(start).Round(time.Millisecond), "err", err)
	if errors.Is(err, context.DeadlineExceeded) {
		srv.Close() // 待ちきれなかった分は切る
	}
	return nil
}

package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	store := NewMemoryStore()
	log.Println("保存先: メモリ（再起動するとデータは消えます）")

	// コンテナの外（ホスト）からアクセスできるよう、全インターフェースで待ち受ける
	server := &http.Server{Addr: "0.0.0.0:" + port, Handler: newMux(store)}

	// SIGINT（Ctrl+C）/ SIGTERM（docker stop）を受け取るとctxがキャンセルされる
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("url-shortener api listening on port %s", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	log.Println("シグナルを受信、シャットダウンします")

	// 新規接続を止め、処理中のリクエストが終わるのを最大10秒待つ
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Println(err)
	}
}

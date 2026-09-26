package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// 接続プールを作り、実際に1回つないで確認する（pgxpool.Newは接続せずに成功するので、
// ここで確かめないと接続先の誤りに最初のリクエストまで気づけない）
func connectDB(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("DBに接続できません: %w", err)
	}
	return pool, nil
}

// 1リクエストにかける時間の上限（DBの問い合わせを含む）
const requestTimeout = 5 * time.Second

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// SIGINT（Ctrl+C）/ SIGTERM（docker stop）を受け取るとctxがキャンセルされる
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// DATABASE_URLがあればPostgreSQL、なければメモリに保存する
	var store Store
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		pool, err := connectDB(ctx, dsn)
		if err != nil {
			log.Fatal(err)
		}
		defer pool.Close()
		store = NewPostgresStore(pool)
		log.Println("保存先: PostgreSQL")
	} else {
		store = NewMemoryStore()
		log.Println("保存先: メモリ（再起動するとデータは消えます）")
	}

	// コンテナの外（ホスト）からアクセスできるよう、全インターフェースで待ち受ける
	server := &http.Server{Addr: "0.0.0.0:" + port, Handler: withTimeout(newMux(store), requestTimeout)}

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

package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"unicode/utf8"

	qrcode "github.com/skip2/go-qrcode"
)

const maxTextLength = 500

// public/ 以下のHTML/CSSを実行ファイルに埋め込む（イメージにファイルをコピーしなくて済む）
//
//go:embed public
var publicFS embed.FS

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// ヘッダー送信後なのでステータスは変えられない。失敗（クライアント切断など）はログに残す
	if err := json.NewEncoder(w).Encode(map[string]string{"error": message}); err != nil {
		log.Println(err)
	}
}

// GET /qr?text=... → QRコードのPNG画像を返す
func handleQR(w http.ResponseWriter, r *http.Request) {
	text := r.URL.Query().Get("text")
	if text == "" {
		writeError(w, http.StatusBadRequest, "text パラメータを指定してください")
		return
	}
	if utf8.RuneCountInString(text) > maxTextLength {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("text は%d文字以内にしてください", maxTextLength))
		return
	}

	png, err := qrcode.Encode(text, qrcode.Medium, 300)
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "QRコードの生成に失敗しました")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	if _, err := w.Write(png); err != nil {
		log.Println(err)
	}
}

// ルーティングを組み立てる。テストからもサーバーを起動せずに呼べるよう main から分けている
func newMux() *http.ServeMux {
	static, err := fs.Sub(publicFS, "public")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /qr", handleQR)
	mux.Handle("GET /", http.FileServerFS(static))
	return mux
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	// コンテナの外（ホスト）からアクセスできるよう、全インターフェースで待ち受ける
	server := &http.Server{Addr: "0.0.0.0:" + port, Handler: newMux()}

	// SIGINT（Ctrl+C）/ SIGTERM（docker stop）を受け取るとctxがキャンセルされる
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("qr-api (go) listening on port %s", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	log.Println("シグナルを受信、シャットダウンします")

	// 新規接続を止め、処理中のリクエストが終わるのを最大10秒待つ（Node版のserver.close()に相当）
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Println(err)
	}
}

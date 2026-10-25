// SNS の MCP サーバー（day37）。読み取りの道具を出す。
//
//	stdio: SNS_API_KEY=sns_… go run . [-api http://127.0.0.1:8101/v2]
//	HTTP : go run . -http 127.0.0.1:8104      （キーはクライアントが Authorization: Bearer sns_… で毎回送る）
//
// stdio の時、stdout は JSON-RPC 専用。ログは必ず stderr に出す（stdout に混ぜるとクライアントが壊れる）。
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	base := flag.String("api", envOr("SNS_API_URL", "http://127.0.0.1:8101/v2"), "SNS の /v2 の URL")
	httpAddr := flag.String("http", "", "指定すると HTTP（Streamable HTTP）で待ち受ける。例: 127.0.0.1:8104")
	write := flag.Bool("write", false, "書き込む道具（create_post・approve_follow_request）も出す。API キーに write の範囲が要る")
	stateful := flag.Bool("stateful", false, "HTTP で従来のセッション（Mcp-Session-Id）を持つ。既定はセッションなし")
	flag.Parse()
	log.SetOutput(os.Stderr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	s := mcp.NewServer(&mcp.Implementation{Name: "sns", Version: "0.1.0"}, nil)

	if *httpAddr == "" {
		key := os.Getenv("SNS_API_KEY")
		if key == "" {
			log.Fatal("SNS_API_KEY（sns_…）がありません。SNS の設定画面で read の範囲のキーを発行してください")
		}
		register(s, newAPIClient(*base, key), *write)
		if err := s.Run(ctx, &mcp.StdioTransport{}); err != nil {
			log.Fatal(err)
		}
		return
	}

	// HTTP: サーバーはキーを持たない。リクエストの Bearer をそのまま /v2 に渡す（day37 ステップ5）
	register(s, newAPIClient(*base, ""), *write)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: !*stateful})
	srv := &http.Server{Addr: *httpAddr, Handler: bearerKey(h)}
	go func() { <-ctx.Done(); srv.Close() }()
	log.Printf("MCP (Streamable HTTP) を待ち受け: http://%s  stateful=%v", *httpAddr, *stateful)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// bearerKey は Authorization: Bearer sns_… を取り出して、そのリクエストの API キーにする。
// 形（sns_ で始まる）だけ見て、本物かどうか・範囲・取り消されたかは /v2 が決める（ここで二重に持たない）。
func bearerKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(key, "sns_") {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", error_description="SNS の API キー（sns_…）を Authorization: Bearer で送ってください"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(withKey(r.Context(), key)))
	})
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

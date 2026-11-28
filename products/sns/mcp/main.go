// SNS の MCP サーバー（day37）。読み取りの道具を出す。
//
//	stdio: SNS_API_KEY=sns_… go run . [-api http://127.0.0.1:8101/v2]
//	HTTP : SNS_MCP_CLIENT_SECRET=… go run . -http 127.0.0.1:8104
//	       OAuth のリソースサーバー（day68 ステップ3）。クライアントは SNS の同意で受け取った aud=この URL のトークンを Bearer で送る。
//	       /v2 へは、AS でトークンを交換（RFC 8693）した aud=/v2 のトークンで呼ぶ（受け取ったトークンは渡さない）
//
// stdio の時、stdout は JSON-RPC 専用。ログは必ず stderr に出す（stdout に混ぜるとクライアントが壊れる）。
package main

import (
	"cmp"
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

func main() {
	base := flag.String("api", envOr("SNS_API_URL", "http://127.0.0.1:8101/v2"), "SNS の /v2 の URL")
	httpAddr := flag.String("http", "", "指定すると HTTP（Streamable HTTP）で待ち受ける。例: 127.0.0.1:8104")
	write := flag.Bool("write", false, "書き込む道具（create_post・approve_follow_request）も出す。write の範囲が要る")
	stateful := flag.Bool("stateful", false, "HTTP で従来のセッション（Mcp-Session-Id）を持つ。既定はセッションなし")
	// OAuth（day68 ステップ3）
	resource := flag.String("resource", "http://127.0.0.1:8104", "自分の正規の URL（トークンの aud・PRM の resource）")
	issuer := flag.String("issuer", envOr("SNS_OAUTH_ISSUER", "http://localhost:8100"), "SNS の認可サーバー（issuer）")
	v2aud := flag.String("v2-audience", "http://localhost:8101/v2", "交換で頼む /v2 の宛先")
	clientID := flag.String("client-id", "sns-mcp", "トークンの交換で名乗る ID（秘密は SNS_MCP_CLIENT_SECRET）")
	labPassthrough := flag.Bool("lab-apikey-passthrough", false, "実験用（day68 ステップ3 の比べ）: day37 の形。Bearer の API キーをそのまま /v2 に渡す")
	labNoCache := flag.Bool("lab-no-exchange-cache", false, "実験用（day68 ステップ3 の比べ）: 交換したトークンを覚えず、毎回替える")
	flag.Parse()
	log.SetOutput(os.Stderr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	s := mcp.NewServer(&mcp.Implementation{Name: "sns", Version: "0.2.0"}, nil)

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

	api := newAPIClient(*base, "")
	mux := http.NewServeMux()
	var h http.Handler
	if *labPassthrough {
		register(s, api, *write)
		h = bearerKey(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: !*stateful}))
	} else {
		secret := os.Getenv("SNS_MCP_CLIENT_SECRET")
		if secret == "" {
			log.Fatal("SNS_MCP_CLIENT_SECRET（トークンの交換の秘密。SNS の OAUTH_EXCHANGE_CLIENTS と同じもの）がありません")
		}
		hc := &http.Client{Timeout: 5 * time.Second}
		meta, err := discoverAS(ctx, hc, *issuer)
		if err != nil {
			log.Fatalf("SNS の認可サーバーのメタデータが取れません: %v", err)
		}
		x := &exchanger{endpoint: meta.TokenEndpoint, audience: *v2aud, clientID: *clientID, secret: secret, http: hc, cache: !*labNoCache, got: map[string]exchanged{}}
		api.bearer = x.token
		register(s, api, *write)

		// PRM（RFC 9728）。ルートとパス付きの両方で出す（クライアントはパス付き → ルートの順に探す）
		prmURL := strings.TrimRight(*resource, "/") + "/.well-known/oauth-protected-resource"
		prm := auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{Resource: *resource, AuthorizationServers: []string{*issuer},
			ScopesSupported: []string{"read", "write"}, BearerMethodsSupported: []string{"header"}, ResourceName: "SNS（MCP）"})
		mux.Handle("/.well-known/oauth-protected-resource", prm)
		mux.Handle("/.well-known/oauth-protected-resource/", prm)

		need := map[string]string{"create_post": "write", "approve_follow_request": "write"}
		mcpH := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: !*stateful})
		h = auth.RequireBearerToken(verifier(*issuer, *resource, &jwks{url: meta.JWKSURI, http: hc}),
			&auth.RequireBearerTokenOptions{ResourceMetadataURL: prmURL, Scopes: []string{"read"}})(requireScopeForTools(need, prmURL, mcpH))
		log.Printf("OAuth: issuer=%s resource=%s token=%s 交換の覚え=%v", *issuer, *resource, meta.TokenEndpoint, !*labNoCache)
	}
	mux.Handle("/", h)
	srv := &http.Server{Addr: *httpAddr, Handler: mux}
	go func() { <-ctx.Done(); srv.Close() }()
	log.Printf("MCP (Streamable HTTP) を待ち受け: http://%s  stateful=%v passthrough=%v", *httpAddr, *stateful, *labPassthrough)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// bearerKey は Authorization: Bearer sns_… を取り出して、そのリクエストの API キーにする（day37。day68 では -lab-apikey-passthrough の時だけ）。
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
	return cmp.Or(os.Getenv(k), def)
}

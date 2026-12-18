// day68 ステップ4: Go SDK のクライアントで、何も知らない状態から SNS の MCP サーバー（OAuth のリソースサーバー）に繋ぐ。
// 401 → PRM → AS のメタデータ → 登録 → ブラウザで同意（Playwright）→ token → 道具、を SDK の AuthorizationCodeHandler に任せ、
// HTTP の往復を全部ログに出す。
//
//	go run . -scenario all        1 最初の接続 → 2 期限切れの後（LAB_OAUTH_ACCESS_TTL=20s）→ 3 範囲の追加 → 4 同じプロセスで2回目の接続
//	go run . -scenario cimd       CIMD の設定と DCR の設定を両方渡す
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

const (
	endpoint = "http://127.0.0.1:8104"
	callback = "http://127.0.0.1:33419/callback"
)

var (
	seq      atomic.Int64
	fetchers atomic.Int64
	shot     = "step4-consent"
)

// logRT は HTTP の往復を順に出す（メソッド・URL・状態・WWW-Authenticate、token の窓口なら grant_type も）
type logRT struct{ next http.RoundTripper }

func (l logRT) RoundTrip(r *http.Request) (*http.Response, error) {
	extra := ""
	if r.Method == http.MethodPost && r.Body != nil && r.GetBody != nil && strings.HasSuffix(r.URL.Path, "/token") {
		b, _ := r.GetBody()
		buf := new(strings.Builder)
		_, _ = fmt.Fprint(buf, readAll(b))
		for _, kv := range strings.Split(buf.String(), "&") {
			if strings.HasPrefix(kv, "grant_type=") || strings.HasPrefix(kv, "resource=") {
				extra += " " + kv
			}
		}
	}
	if m := r.Header.Get("Mcp-Method"); m != "" {
		extra += " Mcp-Method=" + m
		if n := r.Header.Get("Mcp-Name"); n != "" {
			extra += " Mcp-Name=" + n
		}
	}
	if a := r.Header.Get("Authorization"); a != "" {
		extra += " Bearer=" + scopeOf(strings.TrimPrefix(a, "Bearer "))
	}
	resp, err := l.next.RoundTrip(r)
	n := seq.Add(1)
	if err != nil {
		log.Printf("#%d %s %s → error %v", n, r.Method, r.URL, err)
		return nil, err
	}
	www := resp.Header.Get("WWW-Authenticate")
	if www != "" {
		www = "  WWW-Authenticate: " + www
	}
	log.Printf("#%d %s %s%s → %d%s", n, r.Method, r.URL, extra, resp.StatusCode, www)
	return resp, nil
}

func readAll(b interface{ Read([]byte) (int, error) }) string {
	var sb strings.Builder
	p := make([]byte, 4096)
	for {
		n, err := b.Read(p)
		sb.Write(p[:n])
		if err != nil {
			return sb.String()
		}
	}
}

// scopeOf は JWT の scope と exp の残りを短く見せる（中身の確かめはしない。ログ用）
func scopeOf(tok string) string {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return "?"
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Scope string `json:"scope"`
		Exp   int64  `json:"exp"`
		JTI   string `json:"jti"`
	}
	_ = json.Unmarshal(raw, &c)
	return fmt.Sprintf("(scope=%q jti=…%s 残り%ds)", c.Scope, c.JTI[max(0, len(c.JTI)-4):], c.Exp-time.Now().Unix())
}

// fetch は authorize の URL を Playwright で開いて許可し、127.0.0.1:33419 の待ち受けで code・state・iss を受ける
func fetch(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
	k := fetchers.Add(1)
	u := args.URL
	log.Printf("== fetcher（ブラウザ）%d 回目: %s", k, u)
	ln, err := net.Listen("tcp", "127.0.0.1:33419")
	if err != nil {
		return nil, err
	}
	got := make(chan *auth.AuthorizationResult, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path == "/callback" {
			log.Printf("== 戻り先が受けた: code=%s… state=%s iss=%s error=%s", q.Get("code")[:min(8, len(q.Get("code")))], q.Get("state"), q.Get("iss"), q.Get("error"))
			select {
			case got <- &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}:
			default:
			}
		}
		fmt.Fprintln(w, "ok")
	})}
	go srv.Serve(ln)
	defer srv.Close()

	cmd := exec.CommandContext(ctx, "node", "../step4-consent.mjs", u, fmt.Sprintf("%s-%d", shot, k))
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ブラウザで同意できません: %w", err)
	}
	select {
	case r := <-got:
		return r, nil
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("戻り先に届きません")
	}
}

func newHandler(hc *http.Client, cimd bool) (*auth.AuthorizationCodeHandler, error) {
	cfg := &auth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "day68 Go SDK のクライアント", RedirectURIs: []string{callback},
			GrantTypes: []string{"authorization_code", "refresh_token"}, TokenEndpointAuthMethod: "none"}},
		RedirectURL:              callback,
		AuthorizationCodeFetcher: fetch,
		Client:                   hc,
	}
	if cimd {
		// 手元では https の文書を出せない。https のパス付きの URL なら SDK は受ける（AS が取りに行けるかは別）
		cfg.ClientIDMetadataDocumentConfig = &auth.ClientIDMetadataDocumentConfig{URL: os.Getenv("CIMD_URL")}
	}
	return auth.NewAuthorizationCodeHandler(cfg)
}

func connect(ctx context.Context, hc *http.Client, h auth.OAuthHandler) (*mcp.ClientSession, error) {
	c := mcp.NewClient(&mcp.Implementation{Name: "day68-step4", Version: "0.1.0"}, nil)
	return c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: hc, OAuthHandler: h}, nil)
}

func call(ctx context.Context, s *mcp.ClientSession, name string, args map[string]any) {
	start := seq.Load()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		log.Printf(">> %s: エラー %v（往復 %d 回）", name, err, seq.Load()-start)
		return
	}
	txt := ""
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			txt += t.Text
		}
	}
	log.Printf(">> %s: isError=%v 本文=%.160s（往復 %d 回）", name, res.IsError, strings.ReplaceAll(txt, "\n", " "), seq.Load()-start)
}

func main() {
	scenario := flag.String("scenario", "all", "all・cimd")
	wait := flag.Duration("wait", 25*time.Second, "期限切れを待つ長さ（LAB_OAUTH_ACCESS_TTL より長く）")
	flag.Parse()
	log.SetFlags(log.Lmicroseconds)
	ctx := context.Background()
	hc := &http.Client{Transport: logRT{http.DefaultTransport}, Timeout: 60 * time.Second}

	if *scenario == "cimd" {
		shot = "step4-cimd"
		h, err := newHandler(hc, true)
		if err != nil {
			log.Fatalf("handler: %v", err)
		}
		log.Printf("--- CIMD（%s）と DCR を両方渡す", os.Getenv("CIMD_URL"))
		s, err := connect(ctx, hc, h)
		if err != nil {
			log.Fatalf("接続できません: %v（fetcher %d 回）", err, fetchers.Load())
		}
		call(ctx, s, "get_me", nil)
		s.Close()
		return
	}

	h, err := newHandler(hc, false)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("--- 1. 最初の接続 → get_me")
	t0 := time.Now()
	s, err := connect(ctx, hc, h)
	if err != nil {
		log.Fatalf("接続できません: %v", err)
	}
	log.Printf("   接続まで %v（往復 %d 回、fetcher %d 回）", time.Since(t0).Round(time.Millisecond), seq.Load(), fetchers.Load())
	call(ctx, s, "get_me", nil)
	log.Printf("   get_me が通るまでの往復の合計 %d 回", seq.Load())

	log.Printf("--- 2. %v 待って（アクセストークンが切れた後）get_me", *wait)
	time.Sleep(*wait)
	f := fetchers.Load()
	call(ctx, s, "get_me", nil)
	log.Printf("   fetcher の増え %d", fetchers.Load()-f)

	log.Printf("--- 3. read のトークンで create_post（-write の MCP）")
	f = fetchers.Load()
	call(ctx, s, "create_post", map[string]any{"body": "day68 ステップ4 の試し（後で消す）"})
	log.Printf("   fetcher の増え %d", fetchers.Load()-f)
	call(ctx, s, "get_me", nil)
	s.Close()

	log.Printf("--- 4. 同じプロセス・同じ handler で2回目の接続 → get_me")
	f = fetchers.Load()
	before := seq.Load()
	s2, err := connect(ctx, hc, h)
	if err != nil {
		log.Fatalf("2回目の接続: %v", err)
	}
	call(ctx, s2, "get_me", nil)
	log.Printf("   往復 %d 回、fetcher の増え %d", seq.Load()-before, fetchers.Load()-f)
	s2.Close()
}

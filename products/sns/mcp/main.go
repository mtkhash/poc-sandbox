// SNS の MCP サーバー（day37）。標準入出力（stdio）で、読み取りの道具を出す。
//
//	SNS_API_KEY=sns_… go run . [-api http://127.0.0.1:8101/v2]
//
// stdout は JSON-RPC 専用。ログは必ず stderr に出す（stdout に混ぜるとクライアントが壊れる）。
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	base := flag.String("api", envOr("SNS_API_URL", "http://127.0.0.1:8101/v2"), "SNS の /v2 の URL")
	flag.Parse()
	log.SetOutput(os.Stderr)

	key := os.Getenv("SNS_API_KEY")
	if key == "" {
		log.Fatal("SNS_API_KEY（sns_…）がありません。SNS の設定画面で read の範囲のキーを発行してください")
	}

	s := mcp.NewServer(&mcp.Implementation{Name: "sns", Version: "0.1.0"}, nil)
	register(s, newAPIClient(*base, key))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := s.Run(ctx, &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

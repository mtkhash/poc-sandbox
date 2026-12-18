package server

import (
	"net/http"
	"strings"
)

// CORS は、画面（別のオリジン）からの Connect・gRPC-Web を通す（day71 ステップ4）。
// ブラウザは JSON の Content-Type や Connect-Protocol-Version のヘッダーを「普通でない」とみなし、先に OPTIONS（プリフライト）を送る。
// maxAge が空なら Access-Control-Max-Age を付けない（Chromium は5秒だけ覚える）
func CORS(origin, maxAge string, next http.Handler) http.Handler {
	allowHeaders := strings.Join([]string{
		"Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms", "Connect-Accept-Encoding", "Connect-Content-Encoding",
		"Grpc-Timeout", "X-Grpc-Web", "X-User-Agent",
	}, ", ")
	exposeHeaders := strings.Join([]string{"Grpc-Status", "Grpc-Message", "Grpc-Status-Details-Bin"}, ", ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") == origin {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Expose-Headers", exposeHeaders)
			h.Add("Vary", "Origin")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST")
				h.Set("Access-Control-Allow-Headers", allowHeaders)
				if maxAge != "" {
					h.Set("Access-Control-Max-Age", maxAge)
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

package main

// 外向けのドキュメント（day27 ステップ5）。動いている版と同じ仕様（埋め込んだもの）を、印なしで読めるようにし、Redoc で表示する。
// 別の所にドキュメントを置くと、仕様を直してデプロイした時にずれうる。v1 の Link ヘッダーの案内（/docs/v1-to-v2）もここ

import (
	"embed"
	"fmt"
	"net/http"

	"sns-api/oapi"
)

//go:embed docs/v1-to-v2.html
var docsFS embed.FS

// Redoc は、公開から7日たった版に固定する（3.0 は 2026-10-14 公開で、まだ待つ）
const redocJS = "https://cdn.jsdelivr.net/npm/redoc@2.5.4/bundles/redoc.standalone.js"

func docsHandler(mux *http.ServeMux) {
	spec := func(b []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write(b)
		}
	}
	page := func(v string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!doctype html><html lang="ja"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>SNS API %[1]s</title></head><body style="margin:0"><redoc spec-url="/%[1]s/openapi.yaml"></redoc><script src="%[2]s"></script></body></html>`, v, redocJS)
		}
	}
	mux.HandleFunc("GET /v1/openapi.yaml", spec(oapi.V1Spec))
	mux.HandleFunc("GET /v2/openapi.yaml", spec(oapi.V2Spec))
	mux.HandleFunc("GET /docs/v1", page("v1"))
	mux.HandleFunc("GET /docs/v2", page("v2"))
	mux.HandleFunc("GET /docs/v1-to-v2", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, docsFS, "docs/v1-to-v2.html")
	})
	mux.HandleFunc("GET /docs/{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/v2", http.StatusFound)
	})
}

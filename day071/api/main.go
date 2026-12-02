// day71 の掲示板 API（connect-go v2）。1つのポートで Connect・gRPC・gRPC-Web を受ける。
// gRPC は HTTP/2 が要るので、TLS なしの HTTP/2（h2c）も開ける。
package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1/boardv1connect"
	"github.com/mtkhash/poc-sandbox/day071/api/server"
	"github.com/mtkhash/poc-sandbox/day071/api/store"
)

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	pool, err := pgxpool.New(context.Background(), getenv("DATABASE_URL", "postgres://app:app@127.0.0.1:5471/board"))
	if err != nil {
		log.Fatal(err)
	}
	srv := connect.NewServer(server.ValidateInterceptor())
	boardv1connect.RegisterBoardServiceHandler(srv, &server.Board{Store: &store.Store{Pool: pool}, Hub: &server.Hub{}})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, srv)

	p := new(http.Protocols)
	p.SetHTTP1(true)
	p.SetUnencryptedHTTP2(true)
	addr := "127.0.0.1:" + getenv("PORT", "8071")
	log.Printf("listening on %s", addr)
	h := server.CORS(getenv("CORS_ORIGIN", "http://localhost:5173"), os.Getenv("CORS_MAX_AGE"), mux)
	log.Fatal((&http.Server{Addr: addr, Handler: h, Protocols: p}).ListenAndServe())
}

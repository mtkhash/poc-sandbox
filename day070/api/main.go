// day70: day14 の掲示板を GraphQL で。POST /graphql（http://localhost:8070）
package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtkhash/poc-sandbox/day070/api/graph"
	"github.com/mtkhash/poc-sandbox/day070/api/store"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://app:app@127.0.0.1:5470/board"
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatal(err)
	}
	cfg.ConnConfig.Tracer = store.CountTracer{}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	st := &store.Store{Pool: pool}
	srv := handler.New(graph.NewExecutableSchema(graph.Config{Resolvers: &graph.Resolver{Store: st}}))
	srv.AddTransport(transport.POST{})
	srv.SetErrorPresenter(graph.PresentError)
	// 1リクエストの SQL の本数を、応答の extensions.sql に載せる（ステップ2の計測用）
	srv.AroundResponses(func(ctx context.Context, next graphql.ResponseHandler) *graphql.Response {
		resp := next(ctx)
		if c, ok := store.CounterFrom(ctx); ok && resp != nil {
			if resp.Extensions == nil {
				resp.Extensions = map[string]any{}
			}
			resp.Extensions["sql"] = c.Load()
		}
		return resp
	})

	mux := http.NewServeMux()
	mux.Handle("POST /graphql", withCounter(graph.LoaderMiddleware(st, srv)))
	mux.Handle("GET /", playground.Handler("day70", "/graphql"))
	log.Println("listening on 127.0.0.1:8070")
	log.Fatal(http.ListenAndServe("127.0.0.1:8070", mux))
}

func withCounter(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, _ := store.WithCounter(r.Context())
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

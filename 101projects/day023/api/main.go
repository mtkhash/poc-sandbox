package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"board-api/oapi"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/jackc/pgx/v5/pgxpool"
	middleware "github.com/oapi-codegen/nethttp-middleware"
)

func main() {
	ctx := context.Background()
	// 例: postgres://app:app@db:5432/board（compose.yaml）
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("DBの設定が読めません", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		slog.Error("JWT_SECRET を32文字以上で設定してください")
		os.Exit(1)
	}
	cfg := authConfig{
		jwtSecret:    []byte(secret),
		accessTTL:    durationEnv("ACCESS_TTL", 5*time.Minute),
		refreshTTL:   durationEnv("REFRESH_TTL", 7*24*time.Hour),
		sessionTTL:   durationEnv("SESSION_TTL", 7*24*time.Hour),
		cookieSecure: os.Getenv("COOKIE_INSECURE") == "",
	}
	gh := githubConfig{
		clientID:     os.Getenv("GITHUB_CLIENT_ID"),
		clientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
		redirectURL:  cmp.Or(os.Getenv("GITHUB_REDIRECT_URL"), "http://localhost:8095/auth/github/callback"),
		authorizeURL: "https://github.com/login/oauth/authorize",
		tokenURL:     "https://github.com/login/oauth/access_token",
		apiURL:       "https://api.github.com",
	}
	if gh.clientID == "" || gh.clientSecret == "" {
		slog.Warn("GITHUB_CLIENT_ID・GITHUB_CLIENT_SECRET がないので、GitHub のログインは動かない")
	}
	handler, err := newHandler(&server{store: &store{pool: pool}, cfg: cfg, gh: gh})
	if err != nil {
		slog.Error("起動に失敗しました", "err", err)
		os.Exit(1)
	}
	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	slog.Info("listening", "addr", addr)
	if err := http.ListenAndServe(addr, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("サーバーが止まりました", "err", err)
		os.Exit(1)
	}
}

// uuidPattern はRFC 9562（2024年）のUUID。版の桁は1〜8（v6〜v8はRFC 9562で追加）、
// variant の桁は8〜b。全部0（Nil）と全部f（Max）も含める。
const uuidPattern = `^(?:[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`

// durationEnv は、環境変数の期間（例: 15s・5m）を読む。試す時に期限を短くするため
func durationEnv(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return d
	}
	return def
}

// newHandler は、外側から順に identify（誰かを調べる）→ 検証（仕様の security で止める）→ 生成したルーティング、と重ねる
func newHandler(s *server) (http.Handler, error) {
	spec, err := oapi.GetSwagger() // バイナリに埋め込んだ openapi.yaml
	if err != nil {
		return nil, err
	}
	// 仕様の servers（http://localhost:8080）とリクエストのホストを突き合わせない（コンテナの中では別の名前になる）
	spec.Servers = nil
	// kin-openapi は既定では format: uuid を確かめない（素通りして、生成したコードがUUIDに変換する所で
	// ただの文字列の400になった）。検証のミドルウェアで確かめ、ほかの検証と同じ形のエラーにする。
	// kin-openapi の FormatOfStringForUUIDOfRFC4122 は版の桁が [1-5] で、UUIDv7 を弾くので使わない
	openapi3.DefineStringFormatValidator("uuid", openapi3.NewRegexpFormatValidator(uuidPattern))

	validator := middleware.OapiRequestValidatorWithOptions(spec, &middleware.Options{
		Options: openapi3filter.Options{
			MultiError: true, // 最初の1つで止めず、悪いフィールドを全部返す
			// 操作の security に書いた方式ごとに呼ばれる。書かないと、security のある操作は全部「認証の関数がない」で落ちる
			AuthenticationFunc: authenticate,
		},
		ErrorHandlerWithOpts: validationErrorHandler,
	})

	strict := oapi.NewStrictHandlerWithOptions(s, nil, oapi.StrictHTTPServerOptions{
		// 本文がJSONとして読めない時（検証のミドルウェアを通った後なので、ほぼ起きない）
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error(), nil)
		},
		// ハンドラーがエラーを返した時。中身は外に出さず、ログにだけ残す
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.ErrorContext(r.Context(), "handler error", "method", r.Method, "path", r.URL.Path, "err", err)
			writeProblem(w, http.StatusInternalServerError, "", nil)
		},
	})

	mux := http.NewServeMux()
	oapi.HandlerWithOptions(strict, oapi.StdHTTPServerOptions{
		BaseRouter: mux,
		// 生成したコードがパラメーターを変換できない時（検証を通った後なので、ほぼ起きない）。既定はただの文字列
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error(), nil)
		},
	})
	return identify(s.store, s.cfg, validator(mux)), nil
}

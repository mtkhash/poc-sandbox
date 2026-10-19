package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"sns-api/oapi"

	"github.com/exaring/otelpgx"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/jackc/pgx/v5/pgxpool"
	middleware "github.com/oapi-codegen/nethttp-middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

func main() {
	ctx := context.Background()
	stdout := newStdoutHandler(os.Stdout)
	slog.SetDefault(slog.New(stdout))
	shutdownOTel, otelLogs, err := setupOTel(ctx)
	if err != nil {
		slog.Error("OpenTelemetry の設定に失敗しました", "err", err)
		os.Exit(1)
	}
	defer shutdownOTel(context.Background())
	if otelLogs != nil {
		// 標準出力（trace_id 付きの JSON）と Loki の両方に出す（ステップ4）
		slog.SetDefault(slog.New(slog.NewMultiHandler(stdout, otelLogs)))
	}

	dbCfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("DBの設定が読めません", "err", err)
		os.Exit(1)
	}
	// SQL ごとにスパンを作る（リクエストのスパンの子になる）。パラメーター（$1 の値）は既定では記録されない
	dbCfg.ConnConfig.Tracer = otelpgx.NewTracer()
	pool, err := pgxpool.NewWithConfig(ctx, dbCfg)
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
		jwtSecret:  []byte(secret),
		accessTTL:  durationEnv("ACCESS_TTL", 5*time.Minute),
		refreshTTL: durationEnv("REFRESH_TTL", 7*24*time.Hour),
	}
	notify := &notifier{url: os.Getenv("BFF_REVALIDATE_URL"), secret: os.Getenv("REVALIDATE_SECRET"), client: &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)}}
	handler, err := newHandler(&server{store: &store{pool: pool}, cfg: cfg, notify: notify})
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

// uuidPattern は RFC 9562 の UUID（版の桁 1〜8、Nil・Max も含める。day23 と同じ）
const uuidPattern = `^(?:[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`

func durationEnv(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return d
	}
	return def
}

// newHandler は、外側から順に OTel のスパン（ステップ1）→ identify（誰かを調べる）→ 検証（仕様の security で止める）→ 生成したルーティング、と重ねる（day23 と同じ）
func newHandler(s *server) (http.Handler, error) {
	spec, err := oapi.GetSwagger()
	if err != nil {
		return nil, err
	}
	spec.Servers = nil
	openapi3.DefineStringFormatValidator("uuid", openapi3.NewRegexpFormatValidator(uuidPattern))

	validator := middleware.OapiRequestValidatorWithOptions(spec, &middleware.Options{
		Options: openapi3filter.Options{
			MultiError:         true,
			AuthenticationFunc: authenticate,
		},
		ErrorHandlerWithOpts: validationErrorHandler,
	})

	strict := oapi.NewStrictHandlerWithOptions(s, nil, oapi.StrictHTTPServerOptions{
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
		BaseRouter:  mux,
		Middlewares: []oapi.MiddlewareFunc{withRoute},
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error(), nil)
		},
	})
	return withOTel(labFaults(identify(s.cfg, s.store, validator(mux)))), nil
}

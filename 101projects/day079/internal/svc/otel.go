package svc

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync/atomic"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// 分散トレース（day79 ステップ2）。OTEL_EXPORTER_OTLP_ENDPOINT が空なら計装しない（ステップ1と同じ動き）。
// サービス名は OTEL_SERVICE_NAME（SDK が読む）。全件を記録し（AlwaysSample）、溜めて裏で送る（Batch）。

var enabled bool

// ended は、このプロセスで終わったスパンの数（送り先に届いた数と突き合わせる用。GET /debug/spans）
var ended atomic.Int64

type countProc struct{}

func (countProc) OnStart(context.Context, sdktrace.ReadWriteSpan) {}
func (countProc) OnEnd(sdktrace.ReadOnlySpan)                     { ended.Add(1) }
func (countProc) Shutdown(context.Context) error                  { return nil }
func (countProc) ForceFlush(context.Context) error                { return nil }

// SetupOTel は計装を有効にする（送り先がなければ何もしない）。
func SetupOTel(ctx context.Context) {
	// traceparent を読み書きする決まり（W3C Trace Context）
	otel.SetTextMapPropagator(propagation.TraceContext{})
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return
	}
	exp, err := otlptracehttp.New(ctx)
	if err != nil {
		log.Fatalf("otel: %v", err)
	}
	otel.SetTracerProvider(sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithSpanProcessor(countProc{}),
		sdktrace.WithBatcher(exp),
	))
	enabled = true
	log.Printf("otel: on (db=%v)", os.Getenv("OTEL_DB") == "1")
}

// Handler は受け口を計装する（スパンの名前は「メソッド パス」）。GET /debug/spans で終わったスパンの数を返す。
func Handler(mux *http.ServeMux) http.Handler {
	mux.HandleFunc("GET /debug/spans", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, ended.Load())
	})
	if !enabled {
		return mux
	}
	return otelhttp.NewHandler(mux, "server",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method + " " + r.URL.Path }),
		otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/debug/spans" }))
}

// Transport は送り口。計装が有効で plain でなければ、traceparent を載せて client のスパンを作る。
func Transport(base http.RoundTripper, plain bool) http.RoundTripper {
	if !enabled || plain {
		return base
	}
	return otelhttp.NewTransport(base)
}

// poolConfig は、OTEL_DB=1 の時だけ、SQL の文ごとにスパンを作る。
func poolConfig(url string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if enabled && os.Getenv("OTEL_DB") == "1" {
		cfg.ConnConfig.Tracer = otelpgx.NewTracer()
	}
	return cfg, nil
}

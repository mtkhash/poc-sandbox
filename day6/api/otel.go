package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// OpenTelemetryのトレースを設定し、終了時に呼ぶ関数（送り残しを送り切る）を返す。
//
// 送り先・サービス名・サンプリングはコードに書かず、SDKが標準の環境変数から読む:
//   - OTEL_EXPORTER_OTLP_ENDPOINT（例: http://lgtm:4318）
//   - OTEL_SERVICE_NAME（例: api）
//   - OTEL_TRACES_SAMPLER / OTEL_TRACES_SAMPLER_ARG（既定は全部送る）
//
// 送り先が指定されていなければトレースを無効にする（go test・day8のCIなど、LGTMがいない環境）。
// 未指定のまま有効にすると、SDKの既定の localhost:4318 へ送ろうとして失敗し続けるため。
func setupTracing(ctx context.Context) (shutdown func(context.Context) error, err error) {
	// W3C Trace Context（traceparentヘッダー）で、前段（nginx）から来たトレースの続きとしてspanを作る。
	// トレースが無効でも、受け取ったtraceparentを後段へ引き継ぐために設定しておく
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		slog.Info("トレース: 無効（OTEL_EXPORTER_OTLP_ENDPOINT が未設定）")
		return func(context.Context) error { return nil }, nil
	}

	// SDK内部のエラー（送信の失敗など）は、既定では標準のlogパッケージに出る。slog.SetDefault の後だと
	// それがINFOのJSONになり、-p err 相当の絞り込み（level=ERROR）で拾えないので、ERRORで出し直す
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		slog.Error("OpenTelemetryのエラー", "err", err)
	}))

	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	// WithBatcher: spanをためて別のgoroutineでまとめて送る。送り先が落ちていても、
	// リクエストの処理は送信を待たない（あふれた分は捨てられる）
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter))
	otel.SetTracerProvider(tp)
	slog.Info("トレース: 有効", "endpoint", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	return tp.Shutdown, nil
}

// ServeMuxが決めたルート（r.Pattern、例: "GET /api/links"）を、spanの名前とhttp.routeに付ける。
//
// otelhttpも r.Pattern を見てspan名を付け直すが、それは自分が渡した *http.Request に書かれた場合だけ。
// 間にある withRequestLog・withTimeout が r.WithContext でリクエストをコピーするので、
// ServeMuxはコピーの方に Pattern を書き、otelhttpからは見えない（span名が "GET" だけになる）。
// そこでmuxの内側（Patternが分かる所）で付ける
func withRoute(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		route := r.Pattern
		if _, path, ok := strings.Cut(route, " "); ok {
			route = path // "GET /api/links" → "/api/links"（http.routeにはメソッドを含めない）
		}
		span := trace.SpanFromContext(r.Context())
		span.SetName(r.Pattern)
		span.SetAttributes(attribute.String("http.route", route))
		// otelhttpが記録するメトリクス（http.server.request.duration）にもルートを付ける（ステップ5用）
		if l, ok := otelhttp.LabelerFromContext(r.Context()); ok {
			l.Add(attribute.String("http.route", route))
		}
		next(w, r)
	}
}

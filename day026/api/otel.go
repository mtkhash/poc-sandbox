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

// setupOTel は、トレースを OTLP で送るように設定する（day10 の day006/api/otel.go と同じ考え方）。
// 送り先・サービス名・サンプリングはコードに書かず、SDK が標準の環境変数から読む:
//   - OTEL_EXPORTER_OTLP_ENDPOINT（例: http://lgtm:4318）。なければ無効（go test など、送り先がいない所）
//   - OTEL_SERVICE_NAME（例: api）
//   - OTEL_TRACES_SAMPLER / OTEL_TRACES_SAMPLER_ARG（既定は親に従い、親がなければ全部送る）
//
// 返す shutdown は終了時に呼ぶ（ためたスパンを送り切る）
func setupOTel(ctx context.Context) (shutdown func(context.Context) error, err error) {
	// W3C Trace Context（traceparent ヘッダー）で、前段（Next.js）から来たトレースの続きとしてスパンを作る。
	// 無効の時も、受け取った traceparent を後段へ引き継げるように設定しておく
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		slog.Info("OpenTelemetry: 無効（OTEL_EXPORTER_OTLP_ENDPOINT が未設定）")
		return func(context.Context) error { return nil }, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	// WithBatcher: スパンをためて、別の goroutine でまとめて送る。送り先が落ちていても、リクエストは送信を待たない
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter))
	otel.SetTracerProvider(tp)
	slog.Info("OpenTelemetry: 有効（トレース）", "endpoint", endpoint)
	return tp.Shutdown, nil
}

// withOTel は、いちばん外側でリクエストのスパンを作る。WithServerName は day10 ステップ5と同じ（Host ヘッダーで値を増やされない）
func withOTel(next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, "api", otelhttp.WithServerName("api:8080"))
}

// withRoute は、ServeMux が決めたルート（r.Pattern、例: "GET /posts/{postId}"）を、スパンの名前と http.route に付ける。
// otelhttp も r.Pattern を見るが、間の identify が r.WithContext でリクエストをコピーするので、
// ServeMux はコピーの方に Pattern を書き、otelhttp からは見えない（スパンの名前が "GET" だけになる。day10 と同じ）。
// そこで、生成したルーティングの Middlewares（ルートごとに mux の内側で動く）として付ける
func withRoute(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := r.Pattern
		if _, path, ok := strings.Cut(route, " "); ok {
			route = path // "GET /posts/{postId}" → "/posts/{postId}"（http.route にはメソッドを含めない）
		}
		span := trace.SpanFromContext(r.Context())
		span.SetName(r.Pattern)
		span.SetAttributes(attribute.String("http.route", route))
		next.ServeHTTP(w, r)
	})
}

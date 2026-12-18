package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// setupOTel は、トレースとログを OTLP で送るように設定する（day10 の day006/api/otel.go と同じ考え方）。
// 送り先・サービス名・サンプリングはコードに書かず、SDK が標準の環境変数から読む:
//   - OTEL_EXPORTER_OTLP_ENDPOINT（例: http://lgtm:4318）。なければ無効（go test など、送り先がいない所）
//   - OTEL_SERVICE_NAME（例: api）
//   - OTEL_TRACES_SAMPLER / OTEL_TRACES_SAMPLER_ARG（既定は親に従い、親がなければ全部送る）
//
// 返す shutdown は終了時に呼ぶ（ためたスパン・ログを送り切る）。logHandler は slog のログを Loki へ送る Handler（無効の時は nil。ステップ4）
func setupOTel(ctx context.Context) (shutdown func(context.Context) error, logHandler slog.Handler, err error) {
	// W3C Trace Context（traceparent ヘッダー）で、前段（Next.js）から来たトレースの続きとしてスパンを作る。
	// 無効の時も、受け取った traceparent を後段へ引き継げるように設定しておく
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		slog.Info("OpenTelemetry: 無効（OTEL_EXPORTER_OTLP_ENDPOINT が未設定）")
		return func(context.Context) error { return nil }, nil, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, nil, err
	}
	// WithBatcher: スパンをためて、別の goroutine でまとめて送る。送り先が落ちていても、リクエストは送信を待たない
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter))
	otel.SetTracerProvider(tp)

	// ログもスパンと同じく、ためて別の goroutine で送る。trace_id・span_id は、ログを書いた時の ctx から入る
	logExporter, err := otlploghttp.New(ctx)
	if err != nil {
		return nil, nil, err
	}
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)))
	slog.Info("OpenTelemetry: 有効（トレース・ログ）", "endpoint", endpoint)
	shutdown = func(ctx context.Context) error { return errors.Join(tp.Shutdown(ctx), lp.Shutdown(ctx)) }
	return shutdown, otelslog.NewHandler("sns-api", otelslog.WithLoggerProvider(lp)), nil
}

// newStdoutHandler は、標準出力に JSON で出し、ctx のスパンの trace_id・span_id を付ける（day10 の traceHandler と同じ）。
// Loki へ送る方（otelslog）はログの本来の欄に trace_id を入れるので、こちらは標準出力にだけ使う
func newStdoutHandler(w io.Writer) slog.Handler {
	return traceHandler{slog.NewJSONHandler(w, nil)}
}

type traceHandler struct{ slog.Handler }

func (h traceHandler) Handle(ctx context.Context, rec slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		rec.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, rec)
}

func (h traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(attrs)}
}

func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{h.Handler.WithGroup(name)}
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
		// /v1 から来た時は、StripPrefix で外した分を戻す（同じハンドラーなので、そのままだと内部の呼び出しと見分けられない。day27）
		method, route, _ := strings.Cut(r.Pattern, " ") // "GET /posts/{postId}" → "/posts/{postId}"（http.route にはメソッドを含めない）
		route = surfaceFrom(r.Context()) + route
		span := trace.SpanFromContext(r.Context())
		span.SetName(method + " " + route)
		span.SetAttributes(attribute.String("http.route", route))
		next.ServeHTTP(w, r)
	})
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// OpenTelemetryのトレース・ログ・メトリクスを設定する。返すもの:
//   - shutdown: 終了時に呼ぶ関数（送り残しのspan・ログ・メトリクスを送り切る）
//   - logHandler: slogのログをOTLPでLokiへ送るHandler（無効の時はnil）。トレースの文脈（trace_id・span_id）は
//     ログを書いた時のcontextから自動で付く
//
// 送り先・サービス名・サンプリングはコードに書かず、SDKが標準の環境変数から読む:
//   - OTEL_EXPORTER_OTLP_ENDPOINT（例: http://collector:4318）
//   - OTEL_SERVICE_NAME（例: api）
//   - OTEL_TRACES_SAMPLER / OTEL_TRACES_SAMPLER_ARG（既定は全部送る）
//
// 送り先が指定されていなければ無効にする（go test・day8のCIなど、LGTMがいない環境）。
// 未指定のまま有効にすると、SDKの既定の localhost:4318 へ送ろうとして失敗し続けるため。
//
// errLog はOTel自身のエラー（送信の失敗など）を書くロガー。stdoutだけに出すものを渡す。
// OTLPにも流すと、LGTMが落ちている時に「送信失敗のログ」を送ろうとしてまた失敗し、それがまたログになる
func setupOTel(ctx context.Context, errLog *slog.Logger) (shutdown func(context.Context) error, logHandler slog.Handler, err error) {
	// W3C Trace Context（traceparentヘッダー）で、前段（nginx）から来たトレースの続きとしてspanを作る。
	// トレースが無効でも、受け取ったtraceparentを後段へ引き継ぐために設定しておく
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		slog.Info("OpenTelemetry: 無効（OTEL_EXPORTER_OTLP_ENDPOINT が未設定）")
		return func(context.Context) error { return nil }, nil, nil
	}

	// SDK内部のエラー（送信の失敗など）は、既定では標準のlogパッケージに出る。slog.SetDefault の後だと
	// それがINFOのJSONになり、-p err 相当の絞り込み（level=ERROR）で拾えないので、ERRORで出し直す
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		errLog.Error("OpenTelemetryのエラー", "err", err)
	}))

	traceExporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, nil, err
	}
	// WithBatcher: spanをためて別のgoroutineでまとめて送る。送り先が落ちていても、
	// リクエストの処理は送信を待たない（あふれた分は捨てられる）
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExporter))
	otel.SetTracerProvider(tp)

	// ログもspanと同じく、ためて別のgoroutineで送る（BatchProcessor）
	logExporter, err := otlploghttp.New(ctx)
	if err != nil {
		return nil, nil, err
	}
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)))

	// メトリクスは、SDKの中で集計した値を一定間隔（既定60秒、OTEL_METRIC_EXPORT_INTERVAL で変更）でまとめて送る。
	// otelhttp（http.server.request.duration など）と otelpgx（接続プール）が、ここで登録したグローバルの
	// MeterProviderを使う。otelhttpは NewHandler を呼んだ時点のものを使うので、newHandler より先に設定する
	metricExporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, nil, err
	}
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)))
	otel.SetMeterProvider(mp)

	slog.Info("OpenTelemetry: 有効（トレース・ログ・メトリクス）", "endpoint", endpoint)
	shutdown = func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), lp.Shutdown(ctx), mp.Shutdown(ctx))
	}
	return shutdown, otelslog.NewHandler("url-shortener", otelslog.WithLoggerProvider(lp)), nil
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
		// day12: Sentryのトランザクション名も同じ理由で付け直す（sentryhttpも r.Pattern を見るが、コピーの方なので見えない）
		nameSentryTransaction(r)
		next(w, r)
	}
}

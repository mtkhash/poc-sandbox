package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/trace"
)

type requestIDKey struct{}

// nginxが付けたX-Request-IDを使う（web → api のログを同じIDでつなぐため）。
// 直接apiに来た場合（Viteの開発サーバー経由など）は自分で発行する
func requestIDFrom(r *http.Request) string {
	if id := r.Header.Get("X-Request-ID"); id != "" && len(id) <= 64 {
		return id
	}
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// contextに入っているrequest_idを、そのcontextで書いたすべてのログに自動で付けるHandler。
// ハンドラーの中では slog.ErrorContext(r.Context(), ...) と書くだけでよい
type contextHandler struct {
	slog.Handler
}

func (h contextHandler) Handle(ctx context.Context, rec slog.Record) error {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		rec.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, rec)
}

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{h.Handler.WithGroup(name)}
}

// contextに入っているspan（otelhttpが作る）の trace_id・span_id をログに付けるHandler（day10）。
// stdoutのJSONにだけ使う。OTLPで送る方（otelslog）は、ログの本来の欄にtrace_idを入れるので、
// こちらを重ねると属性にも同じ値が二重に入る。
// トレースが無効（送り先なし）でも、nginxから traceparent を受け取っていれば、その trace_id が付く
type traceHandler struct {
	slog.Handler
}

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

// stdoutに出すJSONのHandler（trace_id・span_id 付き）。request_id は外側の contextHandler で付ける
func newStdoutHandler(w io.Writer) slog.Handler {
	return traceHandler{slog.NewJSONHandler(w, nil)}
}

// ステータスコードと書いたバイト数を記録するためのResponseWriter
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK // WriteHeaderを呼ばずにWriteした場合は200
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

// 1リクエストにつき1行、結果をログに出す。5xxはERROR、それ以外はINFO
// （4xxは利用者側の誤りなので、アラートの対象にしないようERRORにはしない）
func withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := requestIDFrom(r)
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		rec := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(rec, r.WithContext(ctx))

		level := slog.LevelInfo
		if rec.status >= 500 {
			level = slog.LevelError
		}
		slog.LogAttrs(ctx, level, "request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.status),
			slog.Int("bytes", rec.bytes),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
		)
	})
}

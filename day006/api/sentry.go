package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/trace"
)

// day12: Sentry（エラー監視）。環境変数 SENTRY_DSN が空なら何もしない（false を返す）。
// sentry.Init は Dsn・Environment を空にすると、環境変数 SENTRY_DSN・SENTRY_ENVIRONMENT を読む
func setupSentry() (bool, error) {
	if os.Getenv("SENTRY_DSN") == "" {
		return false, nil
	}
	// DataCollection は指定しない。指定しないと、以前の SendDefaultPII=false と同じ控えめな既定になる
	// （IPアドレス・リクエストの本文・Cookieを送らない）。1項目でも指定すると、指定しなかった項目は
	// 「すべて集める」になり、受け取ったリクエストの本文（短縮元のURL）まで送る
	err := sentry.Init(sentry.ClientOptions{
		// SENTRY_DEBUG=true で、SDKが何を送ったか（送れなかったか）を標準エラーに出す
		Debug: os.Getenv("SENTRY_DEBUG") == "true",
		// メッセージ（CaptureMessage）にも呼んだ時点のスタックを付ける。panic("文字列") のようにエラー型でない値の
		// panicはメッセージとして送られ、これがないとスタックトレースが付かない
		AttachStacktrace: true,
		// トレース（ステップ7）: sentryhttp がリクエストごとにトランザクションを作る。フロントが付けた
		// sentry-trace・baggage ヘッダーがあれば、その続きにする。学習用なので全部送る（1.0）
		EnableTracing:    true,
		TracesSampleRate: 1.0,
	})
	return err == nil, err
}

// たまっているイベントを送り切る（シャットダウン時）。送れなければ諦める
func flushSentry() {
	sentry.Flush(2 * time.Second)
}

// panicをSentryに送るミドルウェア。リクエストごとにHub（送る時の付加情報の入れ物）を作ってcontextに入れ、
// URL・メソッド・ヘッダー（既定の拒否リストで機密そうなものは除く）をイベントに付ける。
// Repanic: 送った後にpanicし直し、net/httpの既定の動き（スタックをログに出して接続を切る）に任せる
func withSentry(next http.Handler) http.Handler {
	return sentryhttp.New(sentryhttp.Options{Repanic: true}).Handle(withSentryTags(next))
}

// トランザクション名をルート（"GET /{code}" など）にする。URLのままだと短縮コードごとに別の名前になり、
// Sentryの画面で集計できない（day10のspan名と同じ考え方）。muxの内側（withRoute）から呼ぶ
func nameSentryTransaction(r *http.Request) {
	if tx := sentry.TransactionFromContext(r.Context()); tx != nil && r.Pattern != "" {
		tx.Name = r.Pattern
		tx.Source = sentry.SourceRoute
	}
}

// day9の request_id と、day10の trace_id をタグにする。Sentryで request_id を検索すれば同じリクエストのログを、
// ログの request_id からSentryのIssueを探せる
func withSentryTags(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hub := sentry.GetHubFromContext(r.Context()); hub != nil {
			if id, ok := r.Context().Value(requestIDKey{}).(string); ok {
				hub.Scope().SetTag("request_id", id)
			}
			if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
				hub.Scope().SetTag("trace_id", sc.TraceID().String())
			}
		}
		next.ServeHTTP(w, r)
	})
}

// slogのERROR以上で "err" 属性があるログを、SentryのIssue（イベント）にするHandler。
// 公式の sentry-go/slog はログをSentryの「Logs」に送るもので、Issueにはならないので自前で書く。
// "err" のないERROR（5xxの時の1リクエスト1行のログ）は、原因のエラーが別に出ているので送らない（送ると同じ失敗が2件のIssueになる）。
// エラーは CaptureException で送る（型とメッセージで表示され、%w で包んだ元のエラーも段になって出る）。
// ログのメッセージと属性は、イベントの「log」コンテキストに入れる
type sentryErrorHandler struct {
	attrs []slog.Attr
}

func (h sentryErrorHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelError
}

func (h sentryErrorHandler) Handle(ctx context.Context, rec slog.Record) error {
	// リクエストの中ならsentryhttpが作ったHub（URLやrequest_idのタグ付き）、外なら全体のHub
	hub := sentry.GetHubFromContext(ctx)
	if hub == nil {
		hub = sentry.CurrentHub()
	}
	var err error
	logContext := sentry.Context{"message": rec.Message}
	add := func(a slog.Attr) bool {
		if e, ok := a.Value.Any().(error); ok && a.Key == "err" {
			err = e
		}
		logContext[a.Key] = a.Value.String()
		return true
	}
	for _, a := range h.attrs {
		add(a)
	}
	rec.Attrs(add)
	if err == nil {
		return nil
	}

	// 複製したHubに付けて送る。元のHubのScopeを書き換えると、同じHubで並行して送る他のログに混ざる
	local := hub.Clone()
	local.Scope().SetContext("log", logContext)
	local.Scope().AddEventProcessor(trimAboveLogCall(rec.PC))
	if fp := fingerprintFor(err); fp != nil {
		local.Scope().SetFingerprint(fp)
	}
	local.CaptureException(err)
	return nil
}

// Issueのまとめ方（fingerprint）を自分で決めるエラー。nilならSentryの既定（スタックトレースと例外の型・メッセージ）。
// DBにつなげない時は、どのハンドラーで起きても原因は1つなので、1件のIssueにまとめる。
// 既定のままだとハンドラーごとに別のハッシュになり、さらにSentryが似たIssueに自動でまとめることもあって、
// 同じ障害で何件のIssue（何通のメール）になるかが決まらなかった
func fingerprintFor(err error) []string {
	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		return []string{"database-unavailable"}
	}
	return nil
}

// CaptureException はこのHandlerの中で呼ぶので、スタックトレースの一番上がこのHandlerとslogの中になり、
// どのIssueも「sentry.go で起きた」ように見える。slogが記録した、ログを書いた場所（Record.PC）より上のフレームを捨てる
func trimAboveLogCall(pc uintptr) sentry.EventProcessor {
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	return func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
		for i := range event.Exception {
			st := event.Exception[i].Stacktrace
			if st == nil {
				continue
			}
			// Sentryのフレームは古い順（一番上が最後）に並んでいる
			for j := len(st.Frames) - 1; j >= 0; j-- {
				if st.Frames[j].AbsPath == frame.File && st.Frames[j].Lineno == frame.Line {
					st.Frames = st.Frames[:j+1]
					break
				}
			}
		}
		return event
	}
}

func (h sentryErrorHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return sentryErrorHandler{attrs: append(append([]slog.Attr{}, h.attrs...), attrs...)}
}

// グループ（slog.Group）はこのアプリでは使っていないので、そのまま返す
func (h sentryErrorHandler) WithGroup(string) slog.Handler {
	return h
}

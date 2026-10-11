package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// 接続プールを作り、実際に1回つないで確認する（pgxpool.Newは接続せずに成功するので、
// ここで確かめないと接続先の誤りに最初のリクエストまで気づけない）
func connectDB(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	// クエリごとにspanを作る（HTTPリクエストのspanの子になる）。
	// クエリのパラメーター（短縮元のURLなど）は既定では記録されない
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	// 接続プールの状態（使用中・空き・取得待ちの回数と時間など）をメトリクスにする。
	// DBが固まった時に「接続が全部使用中で、取得待ちが積み上がる」様子が見える。
	// メトリクスが無効（送り先なし）の時はグローバルのMeterProviderが何もしない実装なので、呼んでも害はない
	if err := otelpgx.RecordStats(pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// 1リクエストにかける時間の上限（DBの問い合わせを含む）
const requestTimeout = 5 * time.Second

// ミドルウェアを含めたハンドラー全体。otelhttpを一番外側に置き、
// リクエストのログ（withRequestLog）もspanの中で動くようにする
func newHandler(store Store) http.Handler {
	// WithServerName: メトリクスの server.address（Prometheusの server_address ラベル）を固定する。
	// 指定しないとリクエストのHostヘッダーがそのまま入り、外から好きなHostを送られるたびに時系列が増える
	// （ヒストグラムなのでバケットの数だけ増える）。ポートも書かないとHostのポートが使われるので含める
	// withSentry（day12）は withRequestLog の内側に置き、request_id が入ったcontextでHubを作る
	return otelhttp.NewHandler(withRequestLog(withSentry(withTimeout(newMux(store), requestTimeout))), "api",
		otelhttp.WithServerName("api:8080"))
}

func main() {
	// ログを1行1つのJSONにして標準出力に出す（Dockerがstdoutを拾い、jqやLoki/CloudWatchで検索しやすくする）。
	// contextHandlerでリクエストIDを自動で付ける
	stdout := newStdoutHandler(os.Stdout)
	slog.SetDefault(slog.New(contextHandler{stdout}))

	// api cleanup で、サーバーを起動せずに期限切れのリンクを消して終了する（day11。cleanup.go）
	if len(os.Args) > 1 {
		if os.Args[1] != "cleanup" {
			slog.Error("不明なサブコマンドです（使えるのは cleanup のみ）", "arg", os.Args[1])
			os.Exit(2)
		}
		os.Exit(runCleanup(stdout))
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// SIGINT（Ctrl+C）/ SIGTERM（docker stop）を受け取るとctxがキャンセルされる
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownOTel, otelLogs, err := setupOTel(ctx, slog.New(stdout))
	if err != nil {
		slog.Error("OpenTelemetryの設定に失敗しました", "err", err)
		os.Exit(1)
	}
	// 同じログをstdout（docker logs・jq用）とOTLP（Loki用）の両方に出す。request_id は両方に付く
	handlers := []slog.Handler{stdout}
	if otelLogs != nil {
		handlers = append(handlers, otelLogs)
	}
	// day12: SENTRY_DSN があれば、panicとERRORのログをSentryに送る（sentry.go）
	sentryEnabled, err := setupSentry()
	if err != nil {
		slog.Error("Sentryの設定に失敗しました", "err", err)
		os.Exit(1)
	}
	if sentryEnabled {
		defer flushSentry()
		handlers = append(handlers, sentryErrorHandler{})
	}
	if len(handlers) > 1 {
		slog.SetDefault(slog.New(contextHandler{slog.NewMultiHandler(handlers...)}))
	}

	// DATABASE_URLがあればPostgreSQL、なければメモリに保存する
	var store Store
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		pool, err := connectDB(ctx, dsn)
		if err != nil {
			slog.Error("DBに接続できません", "err", err)
			os.Exit(1)
		}
		defer pool.Close()
		store = NewPostgresStore(pool)
		slog.Info("保存先: PostgreSQL")
	} else {
		store = NewMemoryStore()
		slog.Info("保存先: メモリ（再起動するとデータは消えます）")
	}

	// コンテナの外（ホスト）からアクセスできるよう、全インターフェースで待ち受ける
	server := &http.Server{Addr: "0.0.0.0:" + port, Handler: newHandler(store)}

	go func() {
		slog.Info("url-shortener api listening", "port", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("サーバーが停止しました", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("シグナルを受信、シャットダウンします")

	// 新規接続を止め、処理中のリクエストが終わるのを最大10秒待つ
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("シャットダウンに失敗しました", "err", err)
	}
	// 処理中のリクエストが終わってから、たまっているspan・ログを送り切る。
	// 上のshutdownCtxを使い回すと、送り先（LGTM）が固まっている時に残りの時間を全部使い、
	// docker stop の猶予（既定10秒）を超えてSIGKILLされる。送れない時は諦めるよう、別に短い上限を付ける
	otelCtx, cancelOTel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelOTel()
	if err := shutdownOTel(otelCtx); err != nil {
		// OTLPへはもう送れないので、stdoutにだけ出す
		slog.New(stdout).Error("トレース・ログの送信に失敗しました", "err", err)
	}
}

package main

import (
	"context"
	"log/slog"
	"os"
	"time"
)

// cleanup全体（接続を含む）にかける時間の上限。DBが固まっていても、次の実行まで居座らないようにする
const cleanupTimeout = time.Minute

// api cleanup: 期限切れのリンクを消して終了する（day11）。cron・systemdタイマーなどから定期実行する。
// 同じイメージ・同じバイナリを使うので、コンテナからは docker compose run --rm api cleanup で動かせる。
// 戻り値は終了コード。失敗を呼び出し元（cron・タイマー・スケジューラー）に伝える手段はこれしかないので、
// 失敗したら必ず0以外にする
func runCleanup() int {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		slog.Error("cleanup: DATABASE_URL が未設定です")
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	start := time.Now()
	pool, err := connectDB(ctx, dsn)
	if err != nil {
		slog.Error("cleanup: DBに接続できません", "err", err, "duration_ms", time.Since(start).Milliseconds())
		return 1
	}
	defer pool.Close()

	deleted, err := NewPostgresStore(pool).DeleteExpired(ctx)
	if err != nil {
		slog.Error("cleanup: 期限切れのリンクの削除に失敗しました", "err", err, "duration_ms", time.Since(start).Milliseconds())
		return 1
	}
	// 0件でも1行出す。「走ったが消すものがなかった」と「走らなかった」をログで区別できるように
	slog.Info("cleanup: 期限切れのリンクを削除しました", "deleted", deleted, "duration_ms", time.Since(start).Milliseconds())
	return 0
}

package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// cleanup全体（接続を含む）にかける時間の上限。DBが固まっていても、次の実行まで居座らないようにする
const cleanupTimeout = time.Minute

// 多重起動を防ぐadvisory lockの鍵（day11 ステップ6-1）。同じDBにつなぐ cleanup どうしで同じ値を使う。
// 値そのものに意味はなく、他の用途のadvisory lockと重ならなければよい
const cleanupLockKey int64 = 11_0001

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

	// 前の回がまだ動いていたら、今回は何もせずに終わる。
	// cron・systemdタイマーなら flock（同じマシンの上のファイルのロック）でも防げるが、
	// Cloud Run Jobs・ECSは毎回別のマシンで動くので、全員が共有しているDBに「実行中」の札を置く
	locked, unlock, err := tryAdvisoryLock(ctx, pool, cleanupLockKey)
	if err != nil {
		slog.Error("cleanup: ロックの取得に失敗しました", "err", err, "duration_ms", time.Since(start).Milliseconds())
		return 1
	}
	if !locked {
		// 失敗ではないので終了コードは0。ただし「走ったが何もしなかった」ことは、消した件数の0と区別できるように残す
		slog.Info("cleanup: 前の回が実行中のため、今回は何もしません", "skipped", true, "duration_ms", time.Since(start).Milliseconds())
		return 0
	}
	defer unlock()

	deleted, err := NewPostgresStore(pool).DeleteExpired(ctx)
	if err != nil {
		slog.Error("cleanup: 期限切れのリンクの削除に失敗しました", "err", err, "duration_ms", time.Since(start).Milliseconds())
		return 1
	}
	// 0件でも1行出す。「走ったが消すものがなかった」と「走らなかった」をログで区別できるように
	slog.Info("cleanup: 期限切れのリンクを削除しました", "deleted", deleted, "duration_ms", time.Since(start).Milliseconds())
	return 0
}

// PostgreSQLのadvisory lock（セッション単位）を、待たずに取りにいく。取れたら locked=true と、解放する関数を返す。
// セッション単位のロックは「取った接続」に結び付くので、接続プールから1本借りて、解放するまで返さない
// （別の接続で pg_advisory_unlock しても解放されない）。プロセスが落ちて接続が切れた時も、DBが自動で解放する
func tryAdvisoryLock(ctx context.Context, pool *pgxpool.Pool, key int64) (locked bool, unlock func(), err error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return false, nil, err
	}
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&locked); err != nil {
		conn.Release()
		return false, nil, err
	}
	if !locked {
		conn.Release()
		return false, nil, nil
	}
	return true, func() {
		// 削除が期限切れで終わった時も解放できるよう、ctxではなく短い別の期限を使う
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, key); err != nil {
			// 解放に失敗しても、接続を閉じればDBが解放する。プールに戻さず閉じる
			slog.Warn("cleanup: ロックの解放に失敗しました（接続を閉じて解放します）", "err", err)
			// 閉じるのにも失敗した時は、もうできることがない（プロセスが終われば接続は切れる）ので、結果は捨てる
			_ = conn.Conn().Close(unlockCtx)
		}
		conn.Release()
	}, nil
}

package pg

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// replica が落ちた・固まった・大きく遅れた時に、primary で読む（day58 ステップ5）。
//   Timeout : replica での1回の読み取りの上限。超えたら・つながらなければ primary で読み直す
//   Break   : 失敗の後、この間は replica を使わない（毎回 Timeout を待たない。day34 の RATE_REDIS_BREAK と同じ）
//   MaxLag  : 裏で1秒ごとに遅れを見て、これより遅れていれば replica を使わない
// どれも 0 で働かない

// Do は、viewer の読み取り f を、For が選んだ接続で行う。replica で失敗したら primary で読み直す
func (r *Reads) Do(ctx context.Context, viewer *uuid.UUID, f func(ctx context.Context, db *pgxpool.Pool) error) error {
	db := r.For(ctx, viewer)
	if db == r.Primary {
		return f(ctx, db)
	}
	rctx, cancel := ctx, context.CancelFunc(func() {})
	if r.Timeout > 0 {
		rctx, cancel = context.WithTimeout(ctx, r.Timeout)
	}
	err := f(rctx, db)
	cancel()
	if err == nil || errors.Is(err, post.ErrNotFound) || ctx.Err() != nil {
		return err
	}
	if !replicaTrouble(err) {
		return err
	}
	r.trip(ctx, err)
	return f(ctx, r.Primary)
}

// replicaTrouble は、primary で読み直せば済むエラーか。Postgres のエラーのうち SQL の誤りは primary でも同じなので読み直さない。
// 読み直すのは、接続（08）・資源の不足（53）・管理者の操作（57。止める時の 57P01・57P03。day58 ステップ5 で、止める最中の 4 件がこれで 500 になった）と、
// replica で WAL の当てとぶつかって取り消された時（40001）。Postgres のエラーでない物（つながらない・時間切れ）も読み直す
func replicaTrouble(err error) bool {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return true
	}
	switch pe.Code[:2] {
	case "08", "53", "57":
		return true
	}
	return pe.Code == "40001"
}

func (r *Reads) trip(ctx context.Context, err error) {
	if r.Break <= 0 {
		return
	}
	r.mu.Lock()
	first := time.Now().After(r.breakUntil)
	r.breakUntil = time.Now().Add(r.Break)
	r.mu.Unlock()
	if first {
		slog.WarnContext(ctx, "replica で読めません。しばらく primary で読みます", "for", r.Break, "err", err)
	}
}

// usable は、replica を使ってよいか（ブレーカーが開いておらず、遅れが MaxLag 以下）
func (r *Reads) usable() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Now().After(r.breakUntil) && !r.lagging
}

// Watch は、1秒ごとに primary の WAL の位置を記録し、replica がどこまで当てたかと比べる。
// replica がまだ当てていない一番古い記録の時刻から今までを、遅れとみなす（1秒刻み）。
// 書き込みがなければ位置は進まないので、遅らせる設定があっても遅れ 0（古い物はない）
func (r *Reads) Watch(ctx context.Context) {
	if r.Replica == nil || r.MaxLag <= 0 {
		return
	}
	type sample struct {
		at  time.Time
		lsn uint64
	}
	var hist []sample
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		var p, q string
		qctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		errP := r.Primary.QueryRow(qctx, `SELECT pg_current_wal_lsn()::text`).Scan(&p)
		errQ := r.Replica.QueryRow(qctx, `SELECT COALESCE(pg_last_wal_replay_lsn()::text, '0/0')`).Scan(&q)
		cancel()
		if errP != nil {
			continue // primary が見えない時は、判断しない
		}
		now := time.Now()
		hist = append(hist, sample{now, parseLSN(p)})
		var lag time.Duration
		if errQ != nil {
			lag = r.MaxLag + time.Second // 聞けない = 使わない
		} else {
			done := parseLSN(q)
			for _, s := range hist {
				if s.lsn > done {
					lag = now.Sub(s.at)
					break
				}
			}
		}
		// 1分より古い記録は捨てる（それより長く遅れていても、MaxLag を超えているのは同じ）
		for len(hist) > 1 && now.Sub(hist[0].at) > time.Minute {
			hist = hist[1:]
		}
		lagging := lag > r.MaxLag
		r.mu.Lock()
		changed := lagging != r.lagging
		r.lagging = lagging
		r.mu.Unlock()
		if changed {
			slog.WarnContext(ctx, "replica の遅れ", "lag", lag, "use_replica", !lagging, "err", errQ)
		}
	}
}

func parseLSN(s string) uint64 {
	var hi, lo uint64
	fmt.Sscanf(s, "%X/%X", &hi, &lo)
	return hi<<32 | lo
}

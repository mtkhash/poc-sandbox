package pg

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Reads は、読み取りを primary と replica のどちらで読むかを決める（day58 ステップ3）。
// 書いた本人に、書いた物が見えない（read-your-writes が崩れる）のを避ける。Mode:
//
//	""       : いつも replica（Replica が nil なら primary）
//	"sticky" : 書いた後 StickyFor の間、その人の読み取りは primary
//	"lsn"    : 書いた後の WAL の位置（LSN）を覚え、replica がそこまで当てていなければ primary。当てていたら覚えを消す
//
// 覚えはこの台のメモリにだけある。Go を複数台にすると、書いた台と読む台が違えば効かない（day34 と同じ）
type Reads struct {
	Primary   *pgxpool.Pool
	Replica   *pgxpool.Pool
	Mode      string
	StickyFor time.Duration
	// replica が落ちた・固まった・遅れた時（day58 ステップ5。reads_health.go）
	Timeout, Break, MaxLag time.Duration

	mu         sync.Mutex
	wrote      map[uuid.UUID]time.Time // sticky: 書いた時刻
	lsn        map[uuid.UUID]string    // lsn: 書いた後の pg_current_wal_lsn()
	breakUntil time.Time               // この時刻まで replica を使わない
	lagging    bool                    // 遅れが MaxLag を超えている
}

// Wrote は、user が書いた（確定した）後に呼ぶ。lsn では、primary の今の WAL の位置を1回取る
func (r *Reads) Wrote(ctx context.Context, user uuid.UUID) {
	if r == nil || r.Replica == nil {
		return
	}
	switch r.Mode {
	case "sticky":
		r.mu.Lock()
		if r.wrote == nil {
			r.wrote = map[uuid.UUID]time.Time{}
		}
		r.wrote[user] = time.Now()
		r.mu.Unlock()
	case "lsn":
		// 確定の後に取るので、この位置は確定の記録より後ろ。replica がここまで当てていれば、書いた物は見える
		var lsn string
		if err := r.Primary.QueryRow(ctx, `SELECT pg_current_wal_lsn()::text`).Scan(&lsn); err != nil {
			slog.WarnContext(ctx, "LSN を取れません。この人は次も primary で読みます", "err", err)
			lsn = "FFFFFFFF/FFFFFFFF"
		}
		r.mu.Lock()
		if r.lsn == nil {
			r.lsn = map[uuid.UUID]string{}
		}
		r.lsn[user] = lsn
		r.mu.Unlock()
	}
}

// For は、viewer の読み取りに使う接続を返す。ログインしていない人（nil）は書いていないので replica
func (r *Reads) For(ctx context.Context, viewer *uuid.UUID) *pgxpool.Pool {
	if r.Replica == nil || !r.usable() {
		return r.Primary
	}
	if viewer == nil {
		return r.Replica
	}
	switch r.Mode {
	case "sticky":
		r.mu.Lock()
		defer r.mu.Unlock()
		t, ok := r.wrote[*viewer]
		if !ok {
			return r.Replica
		}
		if time.Since(t) < r.StickyFor {
			return r.Primary
		}
		delete(r.wrote, *viewer)
	case "lsn":
		r.mu.Lock()
		lsn, ok := r.lsn[*viewer]
		r.mu.Unlock()
		if !ok {
			return r.Replica
		}
		var caught bool
		qctx, cancel := ctx, context.CancelFunc(func() {})
		if r.Timeout > 0 {
			qctx, cancel = context.WithTimeout(ctx, r.Timeout)
		}
		err := r.Replica.QueryRow(qctx, `SELECT COALESCE(pg_last_wal_replay_lsn() >= $1::pg_lsn, false)`, lsn).Scan(&caught)
		cancel()
		if err != nil {
			r.trip(ctx, err)
		}
		if err != nil || !caught {
			return r.Primary
		}
		r.mu.Lock()
		if r.lsn[*viewer] == lsn { // 聞いている間に、もっと後ろを書いていなければ消す
			delete(r.lsn, *viewer)
		}
		r.mu.Unlock()
	}
	return r.Replica
}

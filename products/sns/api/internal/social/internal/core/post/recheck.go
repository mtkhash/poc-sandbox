package post

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"sns-api/internal/social/internal/core/ai"

	"github.com/google/uuid"
)

// Pending は、判定し直す投稿（day67 ステップ3）。Attempts は、これを含めて何回目か
type Pending struct {
	PostID   uuid.UUID
	Author   string
	Body     string
	Attempts int
}

// Rechecks は、判定せずに載せた（unchecked の）投稿を、係が取り合う口
type Rechecks interface {
	// Claim は、unchecked で、試した回数が max に届かず、誰も借りていない行を n 件まで借りる（lease の間）。
	// 借りるだけですぐコミットする。判定を待つ間、DB の接続も行のロックも持たないため
	Claim(ctx context.Context, n int, lease time.Duration, max int) ([]Pending, error)
	// Save は、判定し直した結果を書く。block なら投稿を隠す。まだ unchecked の時だけ書き、書いたかを返す
	Save(ctx context.Context, id uuid.UUID, mod Moderation) (bool, error)
}

// Recheck は、係の設定。Every が 0 なら回さない
type Recheck struct {
	Every, Lease time.Duration
	Batch, Max   int
}

// RecheckResult は、1周で判定し直した数
type RecheckResult struct {
	Claimed, OK, Review, Blocked, Failed int
}

// RecheckOnce は、unchecked を Batch 件まで借りて、1件ずつ判定し直す。block になった投稿は隠し、書いた人のページの作り置きを捨てさせる。
// 判定できなかった行は、借りた期限が切れたら次の周（どの台でも）がもう一度拾う。Max 回でやめ、人の確認に残る
func (s *Service) RecheckOnce(ctx context.Context, r Recheck) (RecheckResult, error) {
	var res RecheckResult
	// ブレーカーが開いている間は借りに行かない（day67 ステップ4）。借りると、すぐ失敗して試した回数だけが増え、
	// 相手が戻る前に上限に届いて、人の確認に回ってしまう
	if o, ok := s.Moderator.(interface{ Open() bool }); ok && o.Open() {
		return res, nil
	}
	ps, err := s.Rechecks.Claim(ctx, r.Batch, r.Lease, r.Max)
	if err != nil {
		return res, err
	}
	res.Claimed = len(ps)
	for _, p := range ps {
		m, err := s.Moderator.Moderate(ctx, p.Body)
		if errors.Is(err, ai.ErrDisabled) {
			return res, nil
		}
		if errors.Is(err, ai.ErrOpen) {
			// 周の途中で開いた。残りは借りたまま（期限が切れたら拾い直す）。試した回数は 1 ずつ増えている
			res.Failed += len(ps) - res.OK - res.Review - res.Blocked - res.Failed
			return res, nil
		}
		if err != nil {
			res.Failed++
			slog.WarnContext(ctx, "判定し直せませんでした", "post_id", p.PostID, "attempts", p.Attempts, "err", err)
			continue
		}
		mod := Moderation{Verdict: m.Verdict, Categories: m.Categories, Reason: m.Reason, Model: m.Model}
		saved, err := s.Rechecks.Save(ctx, p.PostID, mod)
		if err != nil {
			return res, err
		}
		if !saved {
			continue // 期限が切れて、ほかの台が先に書いた
		}
		switch m.Verdict {
		case "block":
			res.Blocked++
			slog.InfoContext(ctx, "載せた後に block と判定し、隠しました", "post_id", p.PostID, "categories", m.Categories)
			s.Notify.Invalidate(ctx, []string{p.Author}, []string{p.Author})
		case "review":
			res.Review++
		default:
			res.OK++
		}
	}
	return res, nil
}

// RunRecheck は、Every ごとに RecheckOnce を回す。借りられた行がちょうど Batch 件なら、待たずに次の周へ（溜まった分を早く減らす）
func (s *Service) RunRecheck(ctx context.Context, r Recheck) {
	t := time.NewTicker(r.Every)
	defer t.Stop()
	for {
		start := time.Now()
		res, err := s.RecheckOnce(ctx, r)
		if err != nil {
			slog.WarnContext(ctx, "判定し直す係", "err", err)
		}
		if res.Claimed > 0 {
			slog.InfoContext(ctx, "recheck", "claimed", res.Claimed, "ok", res.OK, "review", res.Review, "blocked", res.Blocked, "failed", res.Failed, "ms", time.Since(start).Milliseconds())
		}
		if err == nil && res.Claimed == r.Batch && res.Failed == 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

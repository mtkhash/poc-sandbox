package ai_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"sns-api/internal/social/internal/core/ai"
)

// 閉 → 届かない失敗 3 回で開 → 期限まで呼ばない → 半開の試しは 1 つだけ → 試しが失敗でまた開・成功で閉（day67 ステップ4）
func TestBreaker(t *testing.T) {
	now := time.Unix(0, 0)
	b := &ai.Breaker{Failures: 3, Open: 30 * time.Second, Now: func() time.Time { return now }}
	down := fmt.Errorf("%w: 529", ai.ErrDown)
	for range 2 {
		b.Allow()
		b.Done(down)
	}
	if !b.Allow() || b.IsOpen() {
		t.Fatal("2 回ではまだ閉")
	}
	b.Done(down)
	if b.Allow() || !b.IsOpen() {
		t.Fatal("3 回で開くはず")
	}
	now = now.Add(31 * time.Second)
	if b.IsOpen() {
		t.Fatal("期限の後、試しの前は、係が借りに行ける（day91 ステップ4）")
	}
	if !b.Allow() {
		t.Fatal("期限の後の試しは通す")
	}
	if b.Allow() || !b.IsOpen() {
		t.Fatal("試しは 1 つだけ")
	}
	b.Done(down) // 試しが失敗 → すぐ開
	if b.Allow() {
		t.Fatal("試しの失敗で、また開くはず")
	}
	now = now.Add(31 * time.Second)
	b.Allow()
	b.Done(nil)
	if !b.Allow() || b.IsOpen() {
		t.Fatal("試しが通れば閉")
	}
}

// 中身の失敗（断られた・形が崩れた）と、呼んだ側の取り消しは数えない
func TestBreakerCountsOnlyDown(t *testing.T) {
	b := &ai.Breaker{Failures: 1, Open: time.Minute, Now: time.Now}
	b.Done(fmt.Errorf("%w: stop_reason=refusal", ai.ErrUnavailable))
	b.Done(fmt.Errorf("%w: %w", ai.ErrDown, context.Canceled))
	if b.IsOpen() {
		t.Fatal("数えないはずの失敗で開いた")
	}
	if !errors.Is(ai.ErrOpen, ai.ErrUnavailable) || !errors.Is(ai.ErrDown, ai.ErrUnavailable) {
		t.Fatal("ErrOpen・ErrDown は ErrUnavailable として扱える（今までの 503・unchecked の道に乗る）")
	}
}

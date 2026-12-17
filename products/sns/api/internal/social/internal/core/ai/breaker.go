package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

var (
	// ErrDown は、AI の API に届かなかった・API が失敗を返したこと（5xx・529・時間切れ・401 など。day67 ステップ4）。
	// 断られた・答えの形が崩れた、のような中身の失敗は含まない（相手は生きている）。ブレーカーはこれだけを数える
	ErrDown = fmt.Errorf("%w: AI の API に届かない", ErrUnavailable)
	// ErrOpen は、ブレーカーが開いていて、呼ばずに諦めたこと
	ErrOpen = fmt.Errorf("%w: ブレーカーが開いている", ErrUnavailable)
)

// Breaker は、届かない失敗が Failures 回続いたら、Open の間は呼ばずにすぐ失敗させる（サーキットブレーカー。day67 ステップ4）。
// 開いてから Open が過ぎたら、1回だけ試す（半開）。通れば閉じ、失敗すればまた開く。状態は台ごとのメモリ（day58 の replica と同じ）
type Breaker struct {
	Failures int
	Open     time.Duration
	Now      func() time.Time

	mu        sync.Mutex
	fails     int
	openUntil time.Time // ゼロなら閉
	trial     bool      // 半開の試しが出ている
}

// Allow は、呼んでよいか。開いていれば false。期限が過ぎていれば、最初の1つだけを試しとして通す
func (b *Breaker) Allow() bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.openUntil.IsZero() {
		return true
	}
	if b.Now().Before(b.openUntil) || b.trial {
		return false
	}
	b.trial = true
	return true
}

// IsOpen は、いま呼ばない状態か（係が、借りに行く前に見る）。期限が過ぎて試しがまだなら false。ここで true のままだと、
// 係は借りに行かず、試しも出ないので、誰かが投稿するまで閉じない（day91 ステップ4）
func (b *Breaker) IsOpen() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.openUntil.IsZero() && (b.Now().Before(b.openUntil) || b.trial)
}

// Done は、呼んだ結果を数える。届かない失敗だけを数え、ほかは（失敗でも）相手が生きている印として閉じる
func (b *Breaker) Done(err error) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// 呼んだ側が止めた（画面を閉じた・投稿の持ち時間の外の取り消し）時は、相手の生き死にが分からないので数えない。試しは返す
	if errors.Is(err, context.Canceled) {
		b.trial = false
		return
	}
	if !errors.Is(err, ErrDown) {
		if !b.openUntil.IsZero() {
			slog.Info("ai breaker closed")
		}
		b.fails, b.openUntil, b.trial = 0, time.Time{}, false
		return
	}
	b.fails++
	if b.trial || b.fails >= b.Failures {
		b.openUntil = b.Now().Add(b.Open)
		slog.Warn("ai breaker open", "fails", b.fails, "trial", b.trial, "for", b.Open)
		b.fails, b.trial = 0, false
	}
}

// Package ai は、AI にしてもらうこと（day28）: 投稿の荒らしの判定と、タイムラインの要約。day35 で core に移した。
// AI を呼ぶ相手（Claude API）は adapter/claude。AI を呼べない設定（キーがない）の時は、口が nil で、ErrDisabled を返す
package ai

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrDisabled は、AI の機能が設定されていないこと
	ErrDisabled = errors.New("ai disabled")
	// ErrUnavailable は、AI を呼べなかった・使える答えが返らなかったこと。投稿の判定では「判定せずに通す」に、判定・要約の操作では 503 にする
	ErrUnavailable = errors.New("ai unavailable")
)

// Moderation は、投稿の判定。Verdict は ok・review・block。Model は、判定した AI のモデル（記録に残す）
type Moderation struct {
	Verdict    string
	Categories []string
	Reason     string
	Model      string
}

// Post は、AI に見せる投稿の形
type Post struct {
	ID        uuid.UUID
	Author    string
	CreatedAt time.Time
	Body      string
}

type Summary struct {
	Text    string
	PostIDs []uuid.UUID // 要約の元にした投稿の id（AI に見せた投稿の中のものだけ）
}

// SearchFunc は、見ている人に見える投稿だけを、本文の語で探す（AI に渡す道具）
type SearchFunc func(ctx context.Context, query, author string) ([]Post, error)

type Moderator interface {
	Moderate(ctx context.Context, body string) (Moderation, error)
}

// TextFunc は、要約の続きの文字を受け取る（少しずつ返す時。day67 ステップ2）。nil なら全部できてから返す
type TextFunc func(text string)

type Summarizer interface {
	Summarize(ctx context.Context, timeline []Post, question string, search SearchFunc, onText TextFunc) (Summary, error)
}

// Posts は、AI に見せる投稿を表から引く口。見える範囲の決まりは実装（adapter/pg）の SQL が持つ。
// AI に渡す道具も、ほかの操作と同じ決まりを通す。モデルが何を頼んでも、見えない投稿は返らない
type Posts interface {
	Timeline(ctx context.Context, viewer uuid.UUID, n int) ([]Post, error)
	Search(ctx context.Context, viewer uuid.UUID, query, author string, n int) ([]Post, error)
}

const (
	summaryTimeline = 30 // 要約に見せるタイムラインの件数
	searchHits      = 20 // 道具の検索で返す件数
)

type Service struct {
	Moderator  Moderator  // nil なら判定しない
	Summarizer Summarizer // nil なら要約しない
	Posts      Posts
}

func (s *Service) Moderate(ctx context.Context, body string) (Moderation, error) {
	if s.Moderator == nil {
		return Moderation{}, ErrDisabled
	}
	return s.Moderator.Moderate(ctx, body)
}

// Enabled は、AI の要約が使える設定か。少しずつ返す時に、流し始める前（状態コードを決める前）に確かめる
func (s *Service) Enabled() bool { return s.Summarizer != nil }

func (s *Service) Summarize(ctx context.Context, viewer uuid.UUID, question string) (Summary, error) {
	return s.SummarizeStream(ctx, viewer, question, nil)
}

// SummarizeStream は、Summarize と同じことをし、できた所から onText に渡す（day67 ステップ2）
func (s *Service) SummarizeStream(ctx context.Context, viewer uuid.UUID, question string, onText TextFunc) (Summary, error) {
	if s.Summarizer == nil {
		return Summary{}, ErrDisabled
	}
	timeline, err := s.Posts.Timeline(ctx, viewer, summaryTimeline)
	if err != nil {
		return Summary{}, err
	}
	search := func(ctx context.Context, query, author string) ([]Post, error) {
		return s.Posts.Search(ctx, viewer, query, author, searchHits)
	}
	return s.Summarizer.Summarize(ctx, timeline, question, search, onText)
}

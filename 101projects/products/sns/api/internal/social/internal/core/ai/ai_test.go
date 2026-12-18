package ai_test

import (
	"context"
	"errors"
	"testing"

	"sns-api/internal/social/internal/core/ai"

	"github.com/google/uuid"
)

type fakePosts struct {
	timelineN, searchN int
	timelineFor        uuid.UUID
	calls              int
}

func (f *fakePosts) Timeline(_ context.Context, viewer uuid.UUID, n int) ([]ai.Post, error) {
	f.calls++
	f.timelineFor, f.timelineN = viewer, n
	return []ai.Post{{ID: uuid.New(), Author: "bob", Body: "harbor"}}, nil
}

func (f *fakePosts) Search(_ context.Context, _ uuid.UUID, _, _ string, n int) ([]ai.Post, error) {
	f.calls++
	f.searchN = n
	return nil, nil
}

type fakeSummarizer struct {
	gotTimeline []ai.Post
	gotQuestion string
	searched    bool
}

func (f *fakeSummarizer) Summarize(ctx context.Context, tl []ai.Post, q string, search ai.SearchFunc, _ ai.TextFunc) (ai.Summary, error) {
	f.gotTimeline, f.gotQuestion = tl, q
	_, err := search(ctx, "harbor", "")
	f.searched = err == nil
	return ai.Summary{Text: "要約"}, nil
}

type fakeModerator struct {
	res ai.Moderation
	err error
}

func (f fakeModerator) Moderate(context.Context, string) (ai.Moderation, error) { return f.res, f.err }

var ctx = context.Background()

func TestDisabledWhenNoAI(t *testing.T) {
	posts := &fakePosts{}
	s := &ai.Service{Posts: posts}
	if _, err := s.Moderate(ctx, "x"); !errors.Is(err, ai.ErrDisabled) {
		t.Fatalf("判定: %v", err)
	}
	if _, err := s.Summarize(ctx, uuid.New(), ""); !errors.Is(err, ai.ErrDisabled) {
		t.Fatalf("要約: %v", err)
	}
	if posts.calls != 0 {
		t.Fatalf("使えない設定で表を引いた: %d", posts.calls)
	}
}

func TestModeratePassesThroughResultAndError(t *testing.T) {
	s := &ai.Service{Moderator: fakeModerator{res: ai.Moderation{Verdict: "block", Reason: "攻撃です"}}}
	if m, err := s.Moderate(ctx, "x"); err != nil || m.Verdict != "block" || m.Reason != "攻撃です" {
		t.Fatalf("%+v %v", m, err)
	}
	s = &ai.Service{Moderator: fakeModerator{err: ai.ErrUnavailable}}
	if _, err := s.Moderate(ctx, "x"); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("err: %v", err)
	}
}

func TestSummarizeShowsViewersTimelineAndSearchesAsViewer(t *testing.T) {
	posts, sum := &fakePosts{}, &fakeSummarizer{}
	s := &ai.Service{Summarizer: sum, Posts: posts}
	viewer := uuid.New()
	got, err := s.Summarize(ctx, viewer, "港の話は？")
	if err != nil || got.Text != "要約" {
		t.Fatalf("%+v %v", got, err)
	}
	if posts.timelineFor != viewer || posts.timelineN != 30 || len(sum.gotTimeline) != 1 || sum.gotQuestion != "港の話は？" {
		t.Fatalf("timeline: %+v / %+v", posts, sum)
	}
	if !sum.searched || posts.searchN != 20 {
		t.Fatalf("検索: searched=%v n=%d", sum.searched, posts.searchN)
	}
}

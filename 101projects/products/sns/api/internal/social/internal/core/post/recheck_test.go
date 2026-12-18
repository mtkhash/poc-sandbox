package post_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"sns-api/internal/social/internal/core/ai"
	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
)

// fakeRechecks は、借りる行と書いた結果を覚える
type fakeRechecks struct {
	pending []post.Pending
	saved   map[uuid.UUID]post.Moderation
}

func (f *fakeRechecks) Claim(_ context.Context, n int, _ time.Duration, _ int) ([]post.Pending, error) {
	out := f.pending[:min(n, len(f.pending))]
	f.pending = f.pending[len(out):]
	return out, nil
}

func (f *fakeRechecks) Save(_ context.Context, id uuid.UUID, mod post.Moderation) (bool, error) {
	f.saved[id] = mod
	return true, nil
}

// byBody は、本文の頭の語で答えを替える判定の偽物。"down" は呼べない
type byBody struct{}

func (byBody) Moderate(_ context.Context, body string) (ai.Moderation, error) {
	switch {
	case strings.HasPrefix(body, "down"):
		return ai.Moderation{}, ai.ErrUnavailable
	case strings.HasPrefix(body, "bad"):
		return ai.Moderation{Verdict: "block", Reason: "攻撃です"}, nil
	}
	return ai.Moderation{Verdict: "ok"}, nil
}

// 判定し直して block なら書いた人の作り置きを捨てさせ、呼べなかった行は書かない（期限が切れたら次の周が拾う）（day67 ステップ3）
func TestRecheckOnce(t *testing.T) {
	w := newWorld(byBody{})
	ok, bad, down := uuid.New(), uuid.New(), uuid.New()
	rc := &fakeRechecks{saved: map[uuid.UUID]post.Moderation{}, pending: []post.Pending{
		{PostID: ok, Author: "alice", Body: "hello"}, {PostID: bad, Author: "bob", Body: "bad words"}, {PostID: down, Author: "alice", Body: "down"},
	}}
	w.svc.Rechecks = rc
	res, err := w.svc.RecheckOnce(ctx, post.Recheck{Batch: 10})
	if err != nil {
		t.Fatal(err)
	}
	if res != (post.RecheckResult{Claimed: 3, OK: 1, Blocked: 1, Failed: 1}) {
		t.Fatalf("結果: %+v", res)
	}
	if rc.saved[bad].Verdict != "block" || rc.saved[ok].Verdict != "ok" {
		t.Fatalf("書いた: %+v", rc.saved)
	}
	if _, wrote := rc.saved[down]; wrote {
		t.Fatal("呼べなかった行を書いた")
	}
	if len(w.notes.users) != 1 || w.notes.users[0][0] != "bob" {
		t.Fatalf("作り置きを捨てさせた: %v", w.notes.users)
	}
}

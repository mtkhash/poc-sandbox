package post_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/ai"
	"sns-api/internal/social/internal/core/notice"
	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
)

// fakePosts は、表の偽物。見える範囲の決まりは adapter/pg の SQL にあるので、ここでは invisible に入れた id だけを見えなくする
type fakePosts struct {
	mu        sync.Mutex
	posts     []post.Post // 新しい順
	authors   map[uuid.UUID]uuid.UUID
	names     map[uuid.UUID]string
	invisible map[uuid.UUID]bool
	mods      map[uuid.UUID]post.Moderation
	likes     map[[2]uuid.UUID]bool
	requests  map[string]fakeRequest // 書いた人/鍵（day81 ステップ4）
	users     map[string]struct {
		id     uuid.UUID
		canSee bool
	}
}

func newFake() *fakePosts {
	return &fakePosts{authors: map[uuid.UUID]uuid.UUID{}, names: map[uuid.UUID]string{}, invisible: map[uuid.UUID]bool{}, mods: map[uuid.UUID]post.Moderation{}, likes: map[[2]uuid.UUID]bool{},
		users: map[string]struct {
			id     uuid.UUID
			canSee bool
		}{}}
}

func (f *fakePosts) Create(_ context.Context, author uuid.UUID, body string, _ []uuid.UUID, mod post.Moderation, req post.Request) (post.Post, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := post.Post{ID: uuid.Must(uuid.NewV7()), Body: body, Author: post.Author{Name: f.names[author]}}
	f.posts = append([]post.Post{p}, f.posts...)
	f.authors[p.ID] = author
	f.mods[p.ID] = mod
	if req.Key != "" {
		if f.requests == nil {
			f.requests = map[string]fakeRequest{}
		}
		f.requests[author.String()+"/"+req.Key] = fakeRequest{p, req.Fingerprint}
	}
	return p, nil
}

type fakeRequest struct {
	post post.Post
	fp   []byte
}

func (f *fakePosts) ByRequest(_ context.Context, author uuid.UUID, key string) (post.Post, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[author.String()+"/"+key]
	if !ok {
		return post.Post{}, nil, post.ErrNotFound
	}
	return r.post, r.fp, nil
}

func (f *fakePosts) find(id uuid.UUID) (post.Post, bool) {
	for _, p := range f.posts {
		if p.ID == id && !f.invisible[id] {
			return p, true
		}
	}
	return post.Post{}, false
}

func (f *fakePosts) Get(_ context.Context, _ *uuid.UUID, id uuid.UUID) (post.Post, error) {
	if p, ok := f.find(id); ok {
		return p, nil
	}
	return post.Post{}, post.ErrNotFound
}

func (f *fakePosts) Author(_ context.Context, _ *uuid.UUID, id uuid.UUID) (uuid.UUID, error) {
	if _, ok := f.find(id); !ok {
		return uuid.Nil, post.ErrNotFound
	}
	return f.authors[id], nil
}

func (f *fakePosts) Delete(_ context.Context, id uuid.UUID) error {
	f.posts = slices.DeleteFunc(f.posts, func(p post.Post) bool { return p.ID == id })
	return nil
}

func (f *fakePosts) Like(_ context.Context, viewer, id uuid.UUID, on bool) (post.LikeResult, error) {
	if _, ok := f.find(id); !ok {
		return post.LikeResult{}, post.ErrNotFound
	}
	k := [2]uuid.UUID{viewer, id}
	changed := f.likes[k] != on
	f.likes[k] = on
	return post.LikeResult{AuthorID: f.authors[id], Author: f.names[f.authors[id]], Changed: changed}, nil
}

func (f *fakePosts) Timeline(_ context.Context, _ uuid.UUID, limit int, _ *uuid.UUID) ([]post.Post, error) {
	return f.posts[:min(len(f.posts), limit+1)], nil
}

func (f *fakePosts) UserPosts(_ context.Context, _ *uuid.UUID, author uuid.UUID, limit int, _ *uuid.UUID) ([]post.Post, error) {
	var out []post.Post
	for _, p := range f.posts {
		if f.authors[p.ID] == author {
			out = append(out, p)
		}
	}
	return out[:min(len(out), limit+1)], nil
}

func (f *fakePosts) Visibility(_ context.Context, _ *uuid.UUID, name string) (uuid.UUID, bool, error) {
	u, ok := f.users[name]
	if !ok {
		return uuid.Nil, false, post.ErrNotFound
	}
	return u.id, u.canSee, nil
}

func (f *fakePosts) Entries(_ context.Context, _ uuid.UUID, limit int, _ *uuid.UUID) ([]post.Entry, error) {
	var out []post.Entry
	for _, p := range f.posts[:min(len(f.posts), limit+1)] {
		out = append(out, post.Entry{ID: p.ID, AuthorID: f.authors[p.ID], Body: p.Body})
	}
	return out, nil
}

func (f *fakePosts) LikeParts(context.Context, *uuid.UUID, []uuid.UUID) ([]post.LikePart, error) {
	return nil, nil
}

type fakeModerator struct {
	res ai.Moderation
	err error
}

func (f fakeModerator) Moderate(context.Context, string) (ai.Moderation, error) { return f.res, f.err }

type notes struct{ users, posts [][]string }

func (n *notes) Invalidate(_ context.Context, users, posts []string) {
	n.users, n.posts = append(n.users, users), append(n.posts, posts)
}

type world struct {
	posts  *fakePosts
	svc    *post.Service
	notes  *notes
	events published
	alice  caller.Caller
	bob    caller.Caller
}

func newWorld(mod ai.Moderator) *world {
	w := &world{posts: newFake(), notes: &notes{}, alice: caller.Caller{ID: uuid.New(), Name: "alice"}, bob: caller.Caller{ID: uuid.New(), Name: "bob"}}
	w.posts.names[w.alice.ID], w.posts.names[w.bob.ID] = "alice", "bob"
	w.svc = &post.Service{Posts: w.posts, Moderator: mod, Notify: w.notes, Events: &w.events}
	return w
}

var ctx = context.Background()

func TestCreateRecordsVerdictAndModel(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "review", Categories: []string{"spam"}, Reason: "確かめます", Model: "m1"}})
	p, err := w.svc.Create(ctx, w.alice, "buy now")
	if err != nil {
		t.Fatal(err)
	}
	got := w.posts.mods[p.ID]
	if got.Verdict != "review" || got.Model != "m1" || !slices.Equal(got.Categories, []string{"spam"}) {
		t.Fatalf("記録: %+v", got)
	}
}

func TestCreateBlockedIsNotStoredNorAnnounced(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "block", Reason: "攻撃です", Categories: []string{"harassment"}}})
	_, err := w.svc.Create(ctx, w.alice, "bad")
	var blocked *post.BlockedError
	if !errors.As(err, &blocked) || blocked.Reason != "攻撃です" {
		t.Fatalf("err: %v", err)
	}
	if len(w.posts.posts) != 0 || len(w.notes.users) != 0 {
		t.Fatalf("載せた/知らせた: %d %v", len(w.posts.posts), w.notes.users)
	}
}

func TestCreateWithoutAIOrWhenAIFailsIsUnchecked(t *testing.T) {
	for name, err := range map[string]error{"設定なし": ai.ErrDisabled, "落ちた": ai.ErrUnavailable} {
		w := newWorld(fakeModerator{err: err})
		p, e := w.svc.Create(ctx, w.alice, "hello")
		if e != nil || w.posts.mods[p.ID].Verdict != "unchecked" || w.posts.mods[p.ID].Model != "" {
			t.Fatalf("%s: %v %+v", name, e, w.posts.mods[p.ID])
		}
	}
}

// 同じ鍵の2回目は、新しく作らずに1回目を返す。中身が違えば ErrKeyReused。鍵がなければ毎回作る（day81 ステップ4）
func TestCreateOnceReturnsTheFirstPostForTheSameKey(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	a, err := w.svc.CreateOnce(ctx, w.alice, "k1", "hello")
	if err != nil {
		t.Fatal(err)
	}
	b, err := w.svc.CreateOnce(ctx, w.alice, "k1", "hello")
	if err != nil || b.ID != a.ID || len(w.posts.posts) != 1 {
		t.Fatalf("2回目: %v %v→%v 件数 %d", err, a.ID, b.ID, len(w.posts.posts))
	}
	if _, err := w.svc.CreateOnce(ctx, w.alice, "k1", "changed"); !errors.Is(err, post.ErrKeyReused) {
		t.Fatalf("中身が違う: %v", err)
	}
	w.svc.CreateOnce(ctx, w.alice, "", "hello")
	w.svc.CreateOnce(ctx, w.alice, "", "hello")
	if len(w.posts.posts) != 3 {
		t.Fatalf("鍵なし: %d 件", len(w.posts.posts))
	}
}

func TestCreateNotifiesAuthorsUserAndPosts(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	w.svc.Create(ctx, w.alice, "hello")
	if len(w.notes.users) != 1 || w.notes.users[0][0] != "alice" || w.notes.posts[0][0] != "alice" {
		t.Fatalf("知らせ: %v %v", w.notes.users, w.notes.posts)
	}
}

func TestDeleteOnlyOwnPost(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	p, _ := w.svc.Create(ctx, w.bob, "bob's")
	w.notes.users, w.notes.posts = nil, nil
	if err := w.svc.Delete(ctx, w.alice, p.ID); !errors.Is(err, post.ErrForbidden) {
		t.Fatalf("他人の投稿: %v", err)
	}
	if len(w.posts.posts) != 1 || len(w.notes.users) != 0 {
		t.Fatalf("消えた/知らせた")
	}
	if err := w.svc.Delete(ctx, w.bob, p.ID); err != nil || len(w.posts.posts) != 0 {
		t.Fatalf("自分の投稿: %v", err)
	}
	if len(w.notes.users) != 1 || w.notes.users[0][0] != "bob" {
		t.Fatalf("知らせ: %v", w.notes.users)
	}
}

func TestDeleteInvisiblePostIsNotFound(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	p, _ := w.svc.Create(ctx, w.bob, "secret")
	w.posts.invisible[p.ID] = true
	if err := w.svc.Delete(ctx, w.alice, p.ID); !errors.Is(err, post.ErrNotFound) {
		t.Fatalf("見えない投稿: %v", err)
	}
}

func TestLikeNotifiesPostsOfTheAuthor(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	p, _ := w.svc.Create(ctx, w.bob, "bob's")
	w.notes.users, w.notes.posts = nil, nil
	if err := w.svc.Like(ctx, w.alice, p.ID, true); err != nil {
		t.Fatal(err)
	}
	if len(w.notes.users) != 1 || w.notes.users[0] != nil || w.notes.posts[0][0] != "bob" {
		t.Fatalf("知らせ: %v %v", w.notes.users, w.notes.posts)
	}
	w.posts.invisible[p.ID] = true
	if err := w.svc.Like(ctx, w.alice, p.ID, true); !errors.Is(err, post.ErrNotFound) || len(w.notes.users) != 1 {
		t.Fatalf("見えない投稿: %v", err)
	}
}

// published は、知らせの偽物（day56）
type published []struct {
	to uuid.UUID
	ev notice.Event
}

func (p *published) Publish(_ context.Context, to uuid.UUID, ev notice.Event) {
	*p = append(*p, struct {
		to uuid.UUID
		ev notice.Event
	}{to, ev})
}

// いいねが付いた時だけ書いた人に知らせ、2回目・外した時・自分の投稿には知らせない（day56 ステップ1）
func TestLikePublishesOnlyNewLikesOnOthersPosts(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	p, _ := w.svc.Create(ctx, w.bob, "bob's")
	mine, _ := w.svc.Create(ctx, w.alice, "alice's")
	w.svc.Like(ctx, w.alice, p.ID, true)
	w.svc.Like(ctx, w.alice, p.ID, true)
	w.svc.Like(ctx, w.alice, p.ID, false)
	w.svc.Like(ctx, w.alice, mine.ID, true)
	if len(w.events) != 1 || w.events[0].to != w.bob.ID || w.events[0].ev.Data != (notice.Like{PostID: p.ID, By: "alice"}) {
		t.Fatalf("知らせ: %+v", w.events)
	}
}

func TestTimelineHasNextCursorOnlyWhenThereIsMore(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	for i := 0; i < 3; i++ {
		w.svc.Create(ctx, w.alice, "p")
	}
	page, _ := w.svc.Timeline(ctx, w.alice, 2, nil)
	if len(page.Items) != 2 || page.Next == nil || *page.Next != page.Items[1].ID {
		t.Fatalf("2件: %+v", page)
	}
	page, _ = w.svc.Timeline(ctx, w.alice, 3, nil)
	if len(page.Items) != 3 || page.Next != nil {
		t.Fatalf("ちょうど3件: next=%v", page.Next)
	}
}

func TestEntriesPaginateLikeTimeline(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	for i := 0; i < 3; i++ {
		w.svc.Create(ctx, w.alice, "p")
	}
	page, _ := w.svc.Entries(ctx, w.alice, 1, nil)
	if len(page.Items) != 1 || page.Next == nil || *page.Next != page.Items[0].ID {
		t.Fatalf("%+v", page)
	}
}

func TestUserPostsRespectsVisibility(t *testing.T) {
	w := newWorld(fakeModerator{res: ai.Moderation{Verdict: "ok"}})
	w.posts.users["bob"] = struct {
		id     uuid.UUID
		canSee bool
	}{w.bob.ID, false}
	if _, err := w.svc.UserPosts(ctx, &w.alice.ID, "bob", 20, nil); !errors.Is(err, post.ErrPrivate) {
		t.Fatalf("鍵: %v", err)
	}
	if _, err := w.svc.UserPosts(ctx, &w.alice.ID, "nobody", 20, nil); !errors.Is(err, post.ErrNotFound) {
		t.Fatalf("いない人: %v", err)
	}
	w.posts.users["bob"] = struct {
		id     uuid.UUID
		canSee bool
	}{w.bob.ID, true}
	w.svc.Create(ctx, w.bob, "hello")
	page, err := w.svc.UserPosts(ctx, &w.alice.ID, "bob", 20, nil)
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("見える: %+v %v", page, err)
	}
}

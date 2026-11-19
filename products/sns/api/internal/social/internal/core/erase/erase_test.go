package erase_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"sns-api/internal/social/internal/core/erase"
	"sns-api/internal/social/internal/core/media"

	"github.com/google/uuid"
)

// fakeStore は、消した物を数える偽物の表。2回目に呼ばれても「もう無い」で通る（冪等）
type fakeStore struct {
	posts, uploads, notices int
	calls                   []string
}

func (f *fakeStore) Counterparts(context.Context, uuid.UUID) ([]string, error) {
	return []string{"friend"}, nil
}
func (f *fakeStore) DeletePosts(context.Context, uuid.UUID) error {
	f.calls, f.posts = append(f.calls, "posts"), 0
	return nil
}
func (f *fakeStore) DeleteRelations(context.Context, uuid.UUID) error {
	f.calls = append(f.calls, "relations")
	return nil
}
func (f *fakeStore) Uploads(context.Context, uuid.UUID) ([]media.Record, error) {
	f.calls = append(f.calls, "uploads")
	out := make([]media.Record, f.uploads)
	return out, nil
}
func (f *fakeStore) DeleteNoticesBy(context.Context, string) error {
	f.calls, f.notices = append(f.calls, "notices"), 0
	return nil
}

type fakePurger struct{ s *fakeStore }

func (p fakePurger) Purge(context.Context, media.Record) error { p.s.uploads--; return nil }

// failOnce は、1回目だけストレージを消す所で失敗する（day60 ステップ2 の LAB_ERASE_FAIL=storage の代わり）
type failOnce struct {
	s      *fakeStore
	failed *bool
}

var errStorage = errors.New("ストレージに届かない")

func (p failOnce) Purge(context.Context, media.Record) error {
	if !*p.failed {
		*p.failed = true
		return errStorage
	}
	p.s.uploads--
	return nil
}

type fakeNotify struct{ users, posts []string }

func (n *fakeNotify) Invalidate(_ context.Context, users, posts []string) {
	n.users, n.posts = users, posts
}

// 初回をストレージの所で失敗させても、やり直せば、1回で済んだ時と同じ物が残る（day60 ステップ2）
func TestEraseRetryEndsSame(t *testing.T) {
	ctx := context.Background()
	once := &fakeStore{posts: 2, uploads: 1, notices: 1}
	n1 := &fakeNotify{}
	if err := (&erase.Service{Store: once, Media: fakePurger{once}, Notify: n1}).Erase(ctx, uuid.New(), "quit", 0); err != nil {
		t.Fatal(err)
	}

	retry := &fakeStore{posts: 2, uploads: 1, notices: 1}
	n2 := &fakeNotify{}
	svc := &erase.Service{Store: retry, Media: failOnce{retry, new(bool)}, Notify: n2}
	if err := svc.Erase(ctx, uuid.New(), "quit", 0); !errors.Is(err, errStorage) {
		t.Fatalf("初回は失敗するはず: %v", err)
	}
	if retry.uploads != 1 || retry.notices != 1 || n2.users != nil {
		t.Fatalf("失敗した回は、ストレージ・知らせ・作り置きに触らないはず: %+v", retry)
	}
	if err := svc.Erase(ctx, uuid.New(), "quit", 1); err != nil {
		t.Fatal(err)
	}
	if once.posts+once.uploads+once.notices != 0 || retry.posts != 0 || retry.uploads != 0 || retry.notices != 0 {
		t.Fatalf("残りが違う: once=%+v retry=%+v", once, retry)
	}
	if !slices.Equal(n2.users, []string{"quit", "friend"}) || !slices.Equal(n2.posts, []string{"quit"}) {
		t.Fatalf("作り置きの知らせ: %v %v", n2.users, n2.posts)
	}
}

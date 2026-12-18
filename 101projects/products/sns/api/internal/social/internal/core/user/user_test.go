package user_test

import (
	"context"
	"errors"
	"testing"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/user"

	"github.com/google/uuid"
)

// fakeUsers は、表の偽物。鍵を外すと承認待ちを承認する決まりは user.go にあり、ここは1行ずつ書き換えるだけ
type fakeUsers struct {
	me       map[uuid.UUID]*user.Me
	accepted int // AcceptPendingFollowers が呼ばれた回数
	fail     error
}

func (f *fakeUsers) Me(_ context.Context, id uuid.UUID) (user.Me, error) {
	m, ok := f.me[id]
	if !ok {
		return user.Me{}, user.ErrNotFound
	}
	return *m, nil
}

func (f *fakeUsers) Profile(context.Context, *uuid.UUID, string) (user.Profile, error) {
	return user.Profile{}, user.ErrNotFound
}

func (f *fakeUsers) Parts(_ context.Context, ids []uuid.UUID) ([]user.Part, error) {
	var out []user.Part
	for _, id := range ids {
		if m, ok := f.me[id]; ok {
			out = append(out, user.Part{ID: id, Name: m.Name, DisplayName: m.DisplayName})
		}
	}
	return out, nil
}

func (f *fakeUsers) Atomically(_ context.Context, fn func(user.Tx) error) error { return fn(f) }

func (f *fakeUsers) Update(id uuid.UUID, in user.Update) (user.Me, error) {
	m, ok := f.me[id]
	if !ok {
		return user.Me{}, user.ErrNotFound
	}
	if in.DisplayName != nil {
		m.DisplayName = *in.DisplayName
	}
	if in.Bio != nil {
		m.Bio = *in.Bio
	}
	if in.IsPrivate != nil {
		m.IsPrivate = *in.IsPrivate
	}
	return *m, nil
}

func (f *fakeUsers) AcceptPendingFollowers(uuid.UUID) error { f.accepted++; return f.fail }

type notes struct{ users, posts [][]string }

func (n *notes) Invalidate(_ context.Context, users, posts []string) {
	n.users, n.posts = append(n.users, users), append(n.posts, posts)
}

func setup(private bool) (*fakeUsers, *user.Service, *notes, caller.Caller) {
	id := uuid.New()
	f := &fakeUsers{me: map[uuid.UUID]*user.Me{id: {ID: id, Name: "alice", DisplayName: "A", IsPrivate: private}}}
	n := &notes{}
	return f, &user.Service{Users: f, Notify: n}, n, caller.Caller{ID: id, Name: "alice"}
}

var ctx = context.Background()

func TestUpdateChangesOnlyGivenFields(t *testing.T) {
	_, s, _, me := setup(false)
	bio := "こんにちは"
	u, err := s.Update(ctx, me, user.Update{Bio: &bio})
	if err != nil || u.Bio != bio || u.DisplayName != "A" {
		t.Fatalf("%+v %v", u, err)
	}
}

func TestUpdateNotifiesUserAndPosts(t *testing.T) {
	_, s, n, me := setup(false)
	name := "Alice A"
	s.Update(ctx, me, user.Update{DisplayName: &name})
	if len(n.users) != 1 || n.users[0][0] != "alice" || n.posts[0][0] != "alice" {
		t.Fatalf("知らせ: %v %v", n.users, n.posts)
	}
}

func TestOpeningAPrivateAccountAcceptsPendingFollowers(t *testing.T) {
	f, s, _, me := setup(true)
	off := false
	s.Update(ctx, me, user.Update{IsPrivate: &off})
	if f.accepted != 1 {
		t.Fatalf("承認した回数: %d", f.accepted)
	}
}

func TestStayingPrivateKeepsPendingFollowers(t *testing.T) {
	f, s, _, me := setup(true)
	bio := "x"
	s.Update(ctx, me, user.Update{Bio: &bio})
	if f.accepted != 0 {
		t.Fatalf("承認した回数: %d", f.accepted)
	}
}

func TestUpdateUnknownUserIsNotFoundAndSilent(t *testing.T) {
	_, s, n, _ := setup(false)
	bio := "x"
	_, err := s.Update(ctx, caller.Caller{ID: uuid.New(), Name: "ghost"}, user.Update{Bio: &bio})
	if !errors.Is(err, user.ErrNotFound) || len(n.users) != 0 {
		t.Fatalf("%v %v", err, n.users)
	}
}

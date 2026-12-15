package follow_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/follow"
	"sns-api/internal/social/internal/core/relation"

	"github.com/google/uuid"
)

// fakeFollows は、表の偽物。決まり（鍵なら pending）は follow.go にあり、ここは入れるだけ
type fakeFollows struct {
	mu      sync.Mutex
	users   map[string]uuid.UUID
	private map[string]bool
	edges   map[[2]uuid.UUID]relation.Status
}

func newFake() *fakeFollows {
	return &fakeFollows{users: map[string]uuid.UUID{}, private: map[string]bool{}, edges: map[[2]uuid.UUID]relation.Status{}}
}

func (f *fakeFollows) add(name string, private bool) caller.Caller {
	id := uuid.New()
	f.users[name] = id
	f.private[name] = private
	return caller.Caller{ID: id, Name: name}
}

func (f *fakeFollows) UserID(_ context.Context, name string) (uuid.UUID, error) {
	id, ok := f.users[name]
	if !ok {
		return uuid.Nil, follow.ErrNotFound
	}
	return id, nil
}

func (f *fakeFollows) Follow(ctx context.Context, a uuid.UUID, target string, decide func(relation.Account) (relation.Status, error)) (relation.Status, error) {
	b, err := f.UserID(ctx, target)
	if err != nil {
		return "", err
	}
	st, err := decide(relation.Account{ID: b, Private: f.private[target]})
	if err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if cur, ok := f.edges[[2]uuid.UUID{a, b}]; ok {
		return cur, nil
	}
	f.edges[[2]uuid.UUID{a, b}] = st
	return st, nil
}

func (f *fakeFollows) Unfollow(_ context.Context, a, b uuid.UUID) error {
	delete(f.edges, [2]uuid.UUID{a, b})
	return nil
}

func (f *fakeFollows) Requests(_ context.Context, me uuid.UUID) ([]follow.Summary, error) {
	var out []follow.Summary
	for e, st := range f.edges {
		if e[1] == me && st == relation.Pending {
			for n, id := range f.users {
				if id == e[0] {
					out = append(out, follow.Summary{Name: n, DisplayName: n})
				}
			}
		}
	}
	return out, nil
}

func (f *fakeFollows) answer(me uuid.UUID, from string, to relation.Status, drop bool) error {
	e := [2]uuid.UUID{f.users[from], me}
	if f.edges[e] != relation.Pending {
		return follow.ErrNotFound
	}
	if drop {
		delete(f.edges, e)
	} else {
		f.edges[e] = to
	}
	return nil
}

func (f *fakeFollows) Approve(_ context.Context, me uuid.UUID, from string) error {
	return f.answer(me, from, relation.Accepted, false)
}

func (f *fakeFollows) Reject(_ context.Context, me uuid.UUID, from string) error {
	return f.answer(me, from, "", true)
}

type notes struct{ users [][]string }

func (n *notes) Invalidate(_ context.Context, users, _ []string) {
	n.users = append(n.users, append([]string(nil), users...))
}

func setup() (*fakeFollows, *follow.Service, *notes) {
	f, n := newFake(), &notes{}
	return f, &follow.Service{Follows: f, Notify: n}, n
}

var ctx = context.Background()

func TestFollowPublicIsAcceptedAndPrivateIsPending(t *testing.T) {
	f, s, _ := setup()
	alice := f.add("alice", false)
	f.add("bob", true)
	f.add("carol", false)
	if st, err := s.Follow(ctx, alice, "bob"); err != nil || st != relation.Pending {
		t.Fatalf("鍵: %v %v", st, err)
	}
	if st, err := s.Follow(ctx, alice, "carol"); err != nil || st != relation.Accepted {
		t.Fatalf("鍵なし: %v %v", st, err)
	}
}

func TestFollowAgainReturnsCurrentStatus(t *testing.T) {
	f, s, _ := setup()
	alice := f.add("alice", false)
	bob := f.add("bob", true)
	s.Follow(ctx, alice, "bob")
	s.Answer(ctx, bob, "alice", true)
	if st, _ := s.Follow(ctx, alice, "bob"); st != relation.Accepted {
		t.Fatalf("承認後にもう一度: %v", st)
	}
}

func TestCannotFollowYourselfOrUnknown(t *testing.T) {
	f, s, n := setup()
	alice := f.add("alice", false)
	if _, err := s.Follow(ctx, alice, "alice"); !errors.Is(err, relation.ErrSelf) {
		t.Fatalf("自分: %v", err)
	}
	if _, err := s.Follow(ctx, alice, "nobody"); !errors.Is(err, follow.ErrNotFound) {
		t.Fatalf("知らない人: %v", err)
	}
	if len(n.users) != 0 {
		t.Fatalf("失敗しても知らせた: %v", n.users)
	}
}

func TestChangesNotifyBothUsers(t *testing.T) {
	f, s, n := setup()
	alice := f.add("alice", false)
	bob := f.add("bob", true)
	s.Follow(ctx, alice, "bob")
	s.Answer(ctx, bob, "alice", true)
	s.Unfollow(ctx, alice, "bob")
	want := [][]string{{"alice", "bob"}, {"bob", "alice"}, {"alice", "bob"}}
	for i := range n.users {
		slices.Sort(n.users[i])
		slices.Sort(want[i])
	}
	if !reflect.DeepEqual(n.users, want) {
		t.Fatalf("知らせ: %v", n.users)
	}
}

func TestAnswerWithoutRequestIsNotFound(t *testing.T) {
	f, s, n := setup()
	bob := f.add("bob", true)
	f.add("carol", false)
	for _, approve := range []bool{true, false} {
		if err := s.Answer(ctx, bob, "carol", approve); !errors.Is(err, follow.ErrNotFound) {
			t.Fatalf("approve=%v: %v", approve, err)
		}
	}
	if len(n.users) != 0 {
		t.Fatalf("失敗しても知らせた: %v", n.users)
	}
}

func TestRejectRemovesRequest(t *testing.T) {
	f, s, _ := setup()
	carol := f.add("carol", false)
	bob := f.add("bob", true)
	s.Follow(ctx, carol, "bob")
	if list, _ := s.Requests(ctx, bob); len(list) != 1 {
		t.Fatalf("承認待ち: %v", list)
	}
	if err := s.Answer(ctx, bob, "carol", false); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Requests(ctx, bob); len(list) != 0 {
		t.Fatalf("断った後: %v", list)
	}
}

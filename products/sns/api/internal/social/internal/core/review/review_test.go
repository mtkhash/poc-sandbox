package review_test

import (
	"context"
	"errors"
	"testing"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/review"

	"github.com/google/uuid"
)

type fakeStore struct {
	mods    map[uuid.UUID]bool
	hidden  map[uuid.UUID]bool
	decided int
}

func (f *fakeStore) IsModerator(_ context.Context, id uuid.UUID) (bool, error) { return f.mods[id], nil }
func (f *fakeStore) Queue(context.Context, int, int) ([]review.Item, error)    { return []review.Item{{}}, nil }
func (f *fakeStore) Decide(_ context.Context, _, post uuid.UUID, hide bool, _ string) (string, error) {
	f.decided++
	f.hidden[post] = hide
	return "bob", nil
}

type notes struct{ users []string }

func (n *notes) Invalidate(_ context.Context, users, _ []string) { n.users = append(n.users, users...) }

// 確かめる人でなければ、待ち行列も決定も ErrForbidden で、何も書かない。表から外せば次の呼び出しから断る（day67 ステップ5）
func TestOnlyModeratorsDecide(t *testing.T) {
	ctx := context.Background()
	carol, alice := caller.Caller{ID: uuid.New(), Name: "carol"}, caller.Caller{ID: uuid.New(), Name: "alice"}
	st := &fakeStore{mods: map[uuid.UUID]bool{carol.ID: true}, hidden: map[uuid.UUID]bool{}}
	n := &notes{}
	s := &review.Service{Store: st, Notify: n}
	post := uuid.New()
	if _, err := s.Queue(ctx, alice); !errors.Is(err, review.ErrForbidden) {
		t.Fatalf("alice の待ち行列: %v", err)
	}
	if err := s.Decide(ctx, alice, post, true, ""); !errors.Is(err, review.ErrForbidden) || st.decided != 0 {
		t.Fatalf("alice の決定: %v %d", err, st.decided)
	}
	if err := s.Decide(ctx, carol, post, false, "冗談の範囲"); err != nil || st.hidden[post] || len(n.users) != 1 {
		t.Fatalf("carol の決定: %v %v %v", err, st.hidden, n.users)
	}
	delete(st.mods, carol.ID)
	if _, err := s.Queue(ctx, carol); !errors.Is(err, review.ErrForbidden) {
		t.Fatalf("外した後の carol: %v", err)
	}
}

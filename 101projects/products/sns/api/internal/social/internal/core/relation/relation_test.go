package relation_test

import (
	"errors"
	"testing"

	"sns-api/internal/social/internal/core/relation"

	"github.com/google/uuid"
)

func TestReceive(t *testing.T) {
	bob, alice := uuid.New(), uuid.New()
	for _, c := range []struct {
		name  string
		a     relation.Account
		from  uuid.UUID
		want  relation.Status
		err   error
		keeps bool
	}{
		{"公開", relation.Account{ID: bob}, alice, relation.Accepted, nil, false},
		{"鍵", relation.Account{ID: bob, Private: true}, alice, relation.Pending, nil, true},
		{"自分", relation.Account{ID: bob}, bob, "", relation.ErrSelf, false},
	} {
		got, err := c.a.Receive(c.from)
		if got != c.want || !errors.Is(err, c.err) || c.a.KeepsPending() != c.keeps {
			t.Errorf("%s: %v %v %v", c.name, got, err, c.a.KeepsPending())
		}
	}
}

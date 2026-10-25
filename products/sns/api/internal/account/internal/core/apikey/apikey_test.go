package apikey_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"sns-api/internal/account/internal/core/apikey"
	"sns-api/internal/account/internal/core/token"
	"sns-api/internal/shared/caller"

	"github.com/google/uuid"
)

// fakeKeys は、表の偽物。ハッシュ・先頭・並べた範囲を、受け取ったとおりに覚える
type fakeKeys struct {
	rows   []apikey.Key
	owners map[uuid.UUID]uuid.UUID
	hashes map[uuid.UUID][]byte
}

func (f *fakeKeys) Create(_ context.Context, user uuid.UUID, name, prefix string, hash []byte, scopes []string) (apikey.Key, error) {
	k := apikey.Key{ID: uuid.New(), Name: name, Prefix: prefix, Scopes: scopes, CreatedAt: time.Now()}
	f.rows = append(f.rows, k)
	f.owners[k.ID], f.hashes[k.ID] = user, hash
	return k, nil
}

func (f *fakeKeys) List(_ context.Context, user uuid.UUID) ([]apikey.Key, error) {
	var out []apikey.Key
	for _, k := range f.rows {
		if f.owners[k.ID] == user {
			out = append(out, k)
		}
	}
	return out, nil
}

func (f *fakeKeys) Revoke(_ context.Context, user, id uuid.UUID) error {
	if f.owners[id] != user {
		return apikey.ErrNotFound
	}
	return nil
}

func (f *fakeKeys) Owner(_ context.Context, hash []byte) (apikey.Owner, error) {
	for id, h := range f.hashes {
		if bytes.Equal(h, hash) {
			return apikey.Owner{KeyID: id, UserID: f.owners[id]}, nil
		}
	}
	return apikey.Owner{}, apikey.ErrInvalid
}

func setup() (*fakeKeys, *apikey.Service, caller.Caller) {
	f := &fakeKeys{owners: map[uuid.UUID]uuid.UUID{}, hashes: map[uuid.UUID][]byte{}}
	return f, &apikey.Service{Keys: f}, caller.Caller{ID: uuid.New(), Name: "alice"}
}

var ctx = context.Background()

func TestCreateReturnsSecretOnceAndStoresOnlyItsHash(t *testing.T) {
	f, s, me := setup()
	k, secret, err := s.Create(ctx, me, "script", []string{"write", "read"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(secret, apikey.Prefix) || len(secret) < 40 {
		t.Fatalf("キー: %q", secret)
	}
	if k.Prefix != secret[:len(apikey.Prefix)+8] || strings.Contains(k.Prefix, secret[len(apikey.Prefix)+8:]) {
		t.Fatalf("先頭: %q", k.Prefix)
	}
	if string(f.hashes[k.ID]) != string(token.Hash(secret)) {
		t.Fatal("DB に置くのは、キーそのもののハッシュ（ミドルウェアが同じ形で引く）")
	}
}

func TestScopesAreStoredSortedWithoutChangingTheCallersSlice(t *testing.T) {
	_, s, me := setup()
	in := []string{"write", "read"}
	k, _, _ := s.Create(ctx, me, "script", in)
	if k.Scopes[0] != "read" || k.Scopes[1] != "write" || in[0] != "write" {
		t.Fatalf("保存: %v / 渡した側: %v", k.Scopes, in)
	}
}

func TestEachKeyIsDifferent(t *testing.T) {
	_, s, me := setup()
	_, a, _ := s.Create(ctx, me, "a", []string{"read"})
	_, b, _ := s.Create(ctx, me, "b", []string{"read"})
	if a == b {
		t.Fatal("同じキーができた")
	}
}

func TestOnlyOwnKeysAreListedAndRevoked(t *testing.T) {
	_, s, alice := setup()
	bob := caller.Caller{ID: uuid.New(), Name: "bob"}
	k, _, _ := s.Create(ctx, alice, "a", []string{"read"})
	if list, _ := s.List(ctx, bob); len(list) != 0 {
		t.Fatalf("他人のキーが見える: %v", list)
	}
	if err := s.Revoke(ctx, bob, k.ID); !errors.Is(err, apikey.ErrNotFound) {
		t.Fatalf("他人のキー: %v", err)
	}
	if err := s.Revoke(ctx, alice, k.ID); err != nil {
		t.Fatal(err)
	}
}

func TestAuthenticateFindsTheOwnerOfAnIssuedKeyOnly(t *testing.T) {
	_, svc, me := setup()
	_, secret, err := svc.Create(context.Background(), me, "ci", []string{"posts:read"})
	if err != nil {
		t.Fatal(err)
	}
	o, err := svc.Authenticate(context.Background(), secret)
	if err != nil || o.UserID != me.ID {
		t.Fatalf("持ち主が引けない: %+v, %v", o, err)
	}
	if _, err := svc.Authenticate(context.Background(), secret+"x"); !errors.Is(err, apikey.ErrInvalid) {
		t.Fatalf("知らないキーが ErrInvalid にならない: %v", err)
	}
}

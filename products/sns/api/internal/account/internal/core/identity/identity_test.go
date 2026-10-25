package identity_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"sns-api/internal/account/internal/core/identity"

	"github.com/google/uuid"
)

// fakeIdP は、ID トークンの文字列をそのまま sub として返す。"bad" は確かめられない、"down" は公開鍵を取れない
type fakeIdP struct{}

func (fakeIdP) Verify(_ context.Context, tok, _ string) (identity.Claims, error) {
	switch tok {
	case "bad":
		return identity.Claims{}, identity.ErrInvalid
	case "down":
		return identity.Claims{}, identity.ErrUnavailable
	}
	return identity.Claims{Subject: tok, Email: tok + "@gmail.test", EmailVerified: true}, nil
}

// fakeUsers は、表の偽物。最後の手段を外せない決まりは identity.go にあり、ここは1行ずつ書き換えるだけ
type fakeUsers struct {
	mu       sync.Mutex
	users    map[uuid.UUID]identity.User
	password map[uuid.UUID]bool
	bySub    map[string]uuid.UUID // sub → 利用者
	links    map[uuid.UUID]map[string]string
	names    map[string]bool
	locked   int
}

func newFake() *fakeUsers {
	return &fakeUsers{users: map[uuid.UUID]identity.User{}, password: map[uuid.UUID]bool{}, bySub: map[string]uuid.UUID{}, links: map[uuid.UUID]map[string]string{}, names: map[string]bool{}}
}

func (f *fakeUsers) addPasswordUser(name string) identity.User {
	u := identity.User{ID: uuid.New(), Name: name}
	f.users[u.ID], f.password[u.ID], f.names[name] = u, true, true
	return u
}

func (f *fakeUsers) ByIdentity(_ context.Context, _, sub string) (identity.User, error) {
	id, ok := f.bySub[sub]
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	return f.users[id], nil
}

func (f *fakeUsers) Link(_ context.Context, userID uuid.UUID, provider, sub, _ string, _ bool) (uuid.UUID, error) {
	if owner, ok := f.bySub[sub]; ok {
		return owner, nil
	}
	if _, ok := f.links[userID][provider]; ok {
		return uuid.Nil, identity.ErrHasIdentity
	}
	f.bySub[sub] = userID
	if f.links[userID] == nil {
		f.links[userID] = map[string]string{}
	}
	f.links[userID][provider] = sub
	return userID, nil
}

func (f *fakeUsers) List(_ context.Context, userID uuid.UUID) (identity.Identities, error) {
	out := identity.Identities{HasPassword: f.password[userID], Items: []identity.Identity{}}
	for p := range f.links[userID] {
		out.Items = append(out.Items, identity.Identity{Provider: p})
	}
	return out, nil
}

func (f *fakeUsers) Atomically(_ context.Context, fn func(identity.Tx) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(f)
}

func (f *fakeUsers) CreateUser(name, display string) (identity.User, error) {
	if f.names[name] {
		return identity.User{}, identity.ErrNameTaken
	}
	u := identity.User{ID: uuid.New(), Name: name}
	f.users[u.ID], f.names[name] = u, true
	return u, nil
}

func (f *fakeUsers) AddIdentity(userID uuid.UUID, provider, sub, _ string, _ bool) error {
	if _, ok := f.bySub[sub]; ok {
		return identity.ErrIdentityTaken
	}
	f.bySub[sub] = userID
	if f.links[userID] == nil {
		f.links[userID] = map[string]string{}
	}
	f.links[userID][provider] = sub
	return nil
}

func (f *fakeUsers) LockUser(uuid.UUID) error { f.locked++; return nil }

func (f *fakeUsers) HasPassword(id uuid.UUID) (bool, error) { return f.password[id], nil }

func (f *fakeUsers) CountIdentities(id uuid.UUID, except string) (int, error) {
	n := 0
	for p := range f.links[id] {
		if p != except {
			n++
		}
	}
	return n, nil
}

func (f *fakeUsers) Linked(id uuid.UUID, provider string) (bool, error) {
	_, ok := f.links[id][provider]
	return ok, nil
}

func (f *fakeUsers) DeleteIdentity(id uuid.UUID, provider string) error {
	delete(f.bySub, f.links[id][provider])
	delete(f.links[id], provider)
	return nil
}

type sessions struct{ logged []string }

func (s *sessions) Login(_ context.Context, u identity.User) (identity.Tokens, error) {
	s.logged = append(s.logged, u.Name)
	return identity.Tokens{Access: "access:" + u.Name, Refresh: "refresh", ExpiresIn: 300}, nil
}

func setup() (*fakeUsers, *identity.Service, *sessions) {
	f, ss := newFake(), &sessions{}
	return f, &identity.Service{IdP: fakeIdP{}, Users: f, Sessions: ss}, ss
}

var ctx = context.Background()

func TestDisabledWithoutIdP(t *testing.T) {
	_, s, _ := setup()
	s.IdP = nil
	if _, err := s.Login(ctx, "g1", "n"); !errors.Is(err, identity.ErrDisabled) {
		t.Fatalf("ログイン: %v", err)
	}
	if err := s.Link(ctx, uuid.New(), "g1", "n"); !errors.Is(err, identity.ErrDisabled) {
		t.Fatalf("ひも付け: %v", err)
	}
}

func TestVerifyFailuresAreSummarizedInTwoKinds(t *testing.T) {
	_, s, _ := setup()
	if _, err := s.Login(ctx, "bad", "n"); !errors.Is(err, identity.ErrInvalid) {
		t.Fatalf("bad: %v", err)
	}
	if _, err := s.Login(ctx, "down", "n"); !errors.Is(err, identity.ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
}

func TestLoginNeedsAnExistingLink(t *testing.T) {
	_, s, ss := setup()
	if _, err := s.Login(ctx, "g1", "n"); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("未登録: %v", err)
	}
	if _, err := s.Register(ctx, "g1", "n", "dave", "Dave"); err != nil {
		t.Fatal(err)
	}
	tok, err := s.Login(ctx, "g1", "n")
	if err != nil || tok.Access != "access:dave" || len(ss.logged) != 2 {
		t.Fatalf("%+v %v %v", tok, err, ss.logged)
	}
}

func TestRegisterRefusesTakenNameAndTakenGoogle(t *testing.T) {
	f, s, _ := setup()
	f.addPasswordUser("alice")
	if _, err := s.Register(ctx, "g1", "n", "alice", "A"); !errors.Is(err, identity.ErrNameTaken) {
		t.Fatalf("名前: %v", err)
	}
	s.Register(ctx, "g2", "n", "dave", "D")
	if _, err := s.Register(ctx, "g2", "n", "dave2", "D"); !errors.Is(err, identity.ErrIdentityTaken) {
		t.Fatalf("同じ Google: %v", err)
	}
}

func TestLinkIsIdempotentButNotForSomeoneElsesGoogle(t *testing.T) {
	f, s, _ := setup()
	alice, bob := f.addPasswordUser("alice"), f.addPasswordUser("bob")
	if err := s.Link(ctx, alice.ID, "g1", "n"); err != nil {
		t.Fatal(err)
	}
	if err := s.Link(ctx, alice.ID, "g1", "n"); err != nil {
		t.Fatalf("同じひも付けをもう一度: %v", err)
	}
	if err := s.Link(ctx, alice.ID, "g2", "n"); !errors.Is(err, identity.ErrHasIdentity) {
		t.Fatalf("別の Google: %v", err)
	}
	if err := s.Link(ctx, bob.ID, "g1", "n"); !errors.Is(err, identity.ErrIdentityTaken) {
		t.Fatalf("alice の Google: %v", err)
	}
}

func TestUnlinkKeepsAtLeastOneWayToLogIn(t *testing.T) {
	f, s, _ := setup()
	alice := f.addPasswordUser("alice")
	s.Link(ctx, alice.ID, "g1", "n")
	if err := s.Unlink(ctx, alice.ID); err != nil {
		t.Fatalf("パスワードあり: %v", err)
	}
	if err := s.Unlink(ctx, alice.ID); err != nil {
		t.Fatalf("もう一度（何もしない）: %v", err)
	}
	s.Register(ctx, "g9", "n", "dave", "D")
	dave, _ := f.ByIdentity(ctx, "", "g9")
	if err := s.Unlink(ctx, dave.ID); !errors.Is(err, identity.ErrLastLogin) {
		t.Fatalf("パスワードなし: %v", err)
	}
	if ids, _ := s.List(ctx, dave.ID); ids.HasPassword || len(ids.Items) != 1 {
		t.Fatalf("外れていないはず: %+v", ids)
	}
	if f.locked != 3 {
		t.Fatalf("ロックした回数: %d", f.locked)
	}
}

package core_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"arch/conformance"
	"arch/hexagonal/core"
)

// fakeUsers は、表の偽物。1行ずつ書き換えるだけで、決まりは持たない（決まりは core にある）
type fakeUsers struct {
	mu      sync.Mutex
	rows    map[string]*conformance.State
	people  map[string]core.User
	byEmail map[string]string
	resets  map[string]*reset
	n       int
}
type reset struct {
	userID  string
	expires time.Time
	used    bool
}

func newFake() *fakeUsers {
	return &fakeUsers{rows: map[string]*conformance.State{}, people: map[string]core.User{}, byEmail: map[string]string{}, resets: map[string]*reset{}}
}

func (f *fakeUsers) add(name, email string, keys int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	id := string(rune('a' + f.n))
	f.rows[id] = &conformance.State{PasswordHash: "old-hash", ActiveAPIKeys: keys, ActiveRefresh: 1}
	f.people[id] = core.User{ID: id, Name: name, Email: email}
	f.byEmail[email] = id
	return id
}

func (f *fakeUsers) ByEmail(_ context.Context, email string) (core.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return core.User{}, core.ErrNotFound
	}
	return f.people[id], nil
}

func (f *fakeUsers) CreateReset(_ context.Context, h []byte, userID string, exp time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets[string(h)] = &reset{userID: userID, expires: exp}
	return nil
}

func (f *fakeUsers) Atomically(_ context.Context, fn func(core.Tx) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(f) // 巻き戻しは、このテストでは確かめない
}

func (f *fakeUsers) UseReset(h []byte, now time.Time) (string, bool, error) {
	r := f.resets[string(h)]
	if r == nil || r.used || !now.Before(r.expires) {
		return "", false, nil
	}
	r.used = true
	return r.userID, true, nil
}
func (f *fakeUsers) SetPassword(id, hash string) (core.User, error) {
	f.rows[id].PasswordHash = hash
	return f.people[id], nil
}
func (f *fakeUsers) BumpGeneration(id string) error            { f.rows[id].Generation++; return nil }
func (f *fakeUsers) ExpireOtherResets(string, time.Time) error { return nil }
func (f *fakeUsers) RevokeRefreshTokens(id string, _ time.Time) error {
	f.rows[id].ActiveRefresh = 0
	return nil
}
func (f *fakeUsers) RevokeAPIKeys(id string, _ time.Time) (int64, error) {
	n := int64(f.rows[id].ActiveAPIKeys)
	f.rows[id].ActiveAPIKeys = 0
	return n, nil
}

func TestConformance(t *testing.T) {
	conformance.Run(t, func() *conformance.World {
		users, clock, pwned, mails := newFake(), conformance.NewClock(), &conformance.Pwned{}, &conformance.Mails{}
		c := &core.Core{Users: users, Mail: mails, Pwned: pwned, Limiter: conformance.NewLimiter(3), Clock: clock,
			AppURL: conformance.AppURL, Async: func(f func()) { f() }, Hash: func(p string) (string, error) { return "h:" + p, nil }}
		return &conformance.World{
			Request: c.RequestReset,
			Confirm: func(ctx context.Context, tok, pw string) (conformance.Outcome, error) {
				o, err := c.ConfirmReset(ctx, tok, pw)
				return conformance.Outcome(o), err
			},
			AddUser: users.add,
			State:   func(id string) conformance.State { return *users.rows[id] },
			Clock:   clock, Pwned: pwned, Mails: mails,
		}
	})
}

package service_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"arch/conformance"
	"arch/layered/repository"
	"arch/layered/service"
)

// fakeRepo は、表の偽物。UseReset の中身（トークンを使う・パスワードを替える・世代を進める・ログインと API キーを止める）は
// 本物では SQL の中にあるので、偽物の中にもう一度書かないと、service のテストで「API キーも止める」を確かめられない
type fakeRepo struct {
	mu      sync.Mutex
	users   map[string]*row // id → 行
	byEmail map[string]string
	resets  map[string]*reset
	n       int
}
type row struct {
	repository.User
	conformance.State
}
type reset struct {
	userID  string
	expires time.Time
	used    bool
}

func newFake() *fakeRepo {
	return &fakeRepo{users: map[string]*row{}, byEmail: map[string]string{}, resets: map[string]*reset{}}
}

func (f *fakeRepo) add(name, email string, keys int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	id := string(rune('a' + f.n))
	f.users[id] = &row{User: repository.User{ID: id, Name: name, Email: email}, State: conformance.State{PasswordHash: "old-hash", ActiveAPIKeys: keys, ActiveRefresh: 1}}
	f.byEmail[email] = id
	return id
}

func (f *fakeRepo) UserByEmail(_ context.Context, email string) (repository.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return repository.User{}, repository.ErrNotFound
	}
	return f.users[id].User, nil
}

func (f *fakeRepo) CreateReset(_ context.Context, h []byte, userID string, exp time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets[string(h)] = &reset{userID: userID, expires: exp}
	return nil
}

func (f *fakeRepo) UseReset(_ context.Context, h []byte, pwHash string, now time.Time) (repository.UsedReset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.resets[string(h)]
	if r == nil || r.used || !now.Before(r.expires) {
		return repository.UsedReset{}, repository.ErrInvalid
	}
	r.used = true
	u := f.users[r.userID]
	u.PasswordHash = pwHash
	u.Generation++
	u.ActiveRefresh = 0
	keys := int64(u.ActiveAPIKeys)
	u.ActiveAPIKeys = 0
	return repository.UsedReset{User: u.User, RevokedAPIKeys: keys}, nil
}

func TestConformance(t *testing.T) {
	conformance.Run(t, func() *conformance.World {
		repo, clock, pwned, mails := newFake(), conformance.NewClock(), &conformance.Pwned{}, &conformance.Mails{}
		s := &service.Service{Repo: repo, Mail: mails, Pwned: pwned, Limiter: conformance.NewLimiter(3), Clock: clock,
			AppURL: conformance.AppURL, Async: func(f func()) { f() }, Hash: func(p string) (string, error) { return "h:" + p, nil }}
		return &conformance.World{
			Request: s.Request,
			Confirm: func(ctx context.Context, tok, pw string) (conformance.Outcome, error) {
				o, err := s.Confirm(ctx, tok, pw)
				return conformance.Outcome(o), err
			},
			AddUser: repo.add,
			State:   func(id string) conformance.State { return repo.users[id].State },
			Clock:   clock, Pwned: pwned, Mails: mails,
		}
	})
}

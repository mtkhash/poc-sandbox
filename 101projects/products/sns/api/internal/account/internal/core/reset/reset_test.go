package reset_test

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"sns-api/internal/account/internal/core/reset"
	"sns-api/internal/shared/fake"

	"github.com/google/uuid"
)

// fakeUsers は、表の偽物。1行ずつ書き換えるだけで、決まりは持たない（決まりは reset.go にある）
type fakeUsers struct {
	mu      sync.Mutex
	people  map[uuid.UUID]*person
	byEmail map[string]uuid.UUID
	resets  map[string]*resetRow
}

type person struct {
	reset.User
	passwordHash  string
	generation    int
	activeAPIKeys int
	activeRefresh int
}

type resetRow struct {
	userID  uuid.UUID
	expires time.Time
	used    bool
}

func newFake() *fakeUsers {
	return &fakeUsers{people: map[uuid.UUID]*person{}, byEmail: map[string]uuid.UUID{}, resets: map[string]*resetRow{}}
}

func (f *fakeUsers) add(name, email string, keys int) uuid.UUID {
	id := uuid.New()
	f.people[id] = &person{User: reset.User{ID: id, Name: name, Email: email}, passwordHash: "old-hash", activeAPIKeys: keys, activeRefresh: 1}
	f.byEmail[email] = id
	return id
}

func (f *fakeUsers) ByEmail(_ context.Context, email string) (reset.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return reset.User{}, reset.ErrNotFound
	}
	return f.people[id].User, nil
}

func (f *fakeUsers) CreateReset(_ context.Context, h []byte, userID uuid.UUID, exp time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets[string(h)] = &resetRow{userID: userID, expires: exp}
	return nil
}

func (f *fakeUsers) Atomically(_ context.Context, fn func(reset.Tx) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(f) // 巻き戻しは、このテストでは確かめない
}

func (f *fakeUsers) UseReset(h []byte, now time.Time) (uuid.UUID, bool, error) {
	r := f.resets[string(h)]
	if r == nil || r.used || !now.Before(r.expires) {
		return uuid.Nil, false, nil
	}
	r.used = true
	return r.userID, true, nil
}

func (f *fakeUsers) SetPassword(id uuid.UUID, hash string) (reset.User, error) {
	f.people[id].passwordHash = hash
	return f.people[id].User, nil
}

func (f *fakeUsers) BumpGeneration(id uuid.UUID) error { f.people[id].generation++; return nil }

func (f *fakeUsers) ExpireOtherResets(uuid.UUID, time.Time) error { return nil }

func (f *fakeUsers) RevokeRefreshTokens(id uuid.UUID, _ time.Time) error {
	f.people[id].activeRefresh = 0
	return nil
}

func (f *fakeUsers) RevokeAPIKeys(id uuid.UUID, _ time.Time) (int64, error) {
	n := int64(f.people[id].activeAPIKeys)
	f.people[id].activeAPIKeys = 0
	return n, nil
}

type plainPasswords struct{}

func (plainPasswords) Hash(pw string) (string, error) { return "h:" + pw, nil }

type world struct {
	users *fakeUsers
	svc   *reset.Service
	clock *fake.Clock
	pwned *fake.Pwned
	mails *fake.Mails
}

func newWorld() *world {
	w := &world{users: newFake(), clock: fake.NewClock(), pwned: &fake.Pwned{}, mails: &fake.Mails{}}
	w.svc = &reset.Service{Users: w.users, Mail: w.mails, Pwned: w.pwned, Passwords: plainPasswords{}, Limiter: fake.NewLimiter(3),
		Clock: w.clock, AppURL: "http://app.test", Async: func(f func()) { f() }}
	return w
}

var tokenRe = regexp.MustCompile(`#token=([A-Za-z0-9_-]+)`)

// request は、リセットを頼んで、メールからトークンを取り出す
func (w *world) request(t *testing.T, email string) string {
	t.Helper()
	if err := w.svc.Request(context.Background(), email, "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	mails := w.mails.All()
	m := tokenRe.FindStringSubmatch(mails[len(mails)-1].Body)
	if m == nil {
		t.Fatalf("メールにリンクがない: %q", mails[len(mails)-1].Body)
	}
	return m[1]
}

func TestUnknownEmailGetsNothing(t *testing.T) {
	w := newWorld()
	if err := w.svc.Request(context.Background(), "nobody@example.com", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if n := len(w.mails.All()); n != 0 {
		t.Fatalf("メール %d 通", n)
	}
}

func TestLinkUsesConfiguredURL(t *testing.T) {
	w := newWorld()
	w.users.add("alice", "alice@example.com", 0)
	if err := w.svc.Request(context.Background(), " Alice@Example.com ", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	mails := w.mails.All()
	if len(mails) != 1 || mails[0].To != "alice@example.com" || !strings.Contains(mails[0].Body, "http://app.test/reset/confirm#token=") || !strings.Contains(mails[0].Body, "30分以内") {
		t.Fatalf("メール: %+v", mails)
	}
}

func TestConfirmChangesPasswordAndStopsOldLogins(t *testing.T) {
	w := newWorld()
	id := w.users.add("alice", "alice@example.com", 2)
	token := w.request(t, "alice@example.com")
	res, err := w.svc.Confirm(context.Background(), token, "new-password-123")
	if err != nil || res.Outcome != reset.OK {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	p := w.users.people[id]
	if p.passwordHash != "h:new-password-123" || p.generation != 1 || p.activeAPIKeys != 0 || p.activeRefresh != 0 {
		t.Fatalf("state: %+v", p)
	}
	mails := w.mails.All()
	if len(mails) != 2 || !strings.Contains(mails[1].Body, "API キー 2 個") {
		t.Fatalf("メール: %+v", mails)
	}
}

func TestLinkWorksOnce(t *testing.T) {
	w := newWorld()
	w.users.add("alice", "alice@example.com", 0)
	token := w.request(t, "alice@example.com")
	w.svc.Confirm(context.Background(), token, "new-password-123")
	if res, _ := w.svc.Confirm(context.Background(), token, "another-password-1"); res.Outcome != reset.Invalid {
		t.Fatalf("2回目: %+v", res)
	}
}

func TestLinkExpiresAfterTTL(t *testing.T) {
	w := newWorld()
	w.users.add("alice", "alice@example.com", 0)
	token := w.request(t, "alice@example.com")
	w.clock.Advance(reset.TTL + time.Minute)
	if res, _ := w.svc.Confirm(context.Background(), token, "new-password-123"); res.Outcome != reset.Invalid {
		t.Fatalf("期限後: %+v", res)
	}
}

func TestBreachedPasswordIsRefusedAndLinkSurvives(t *testing.T) {
	w := newWorld()
	w.users.add("alice", "alice@example.com", 0)
	w.pwned.Breach("password123456")
	token := w.request(t, "alice@example.com")
	if res, _ := w.svc.Confirm(context.Background(), token, "password123456"); res.Outcome != reset.Breached || res.Seen != 1234 {
		t.Fatalf("漏えい済み: %+v", res)
	}
	if res, _ := w.svc.Confirm(context.Background(), token, "new-password-123"); res.Outcome != reset.OK {
		t.Fatalf("あとで別のパスワード: %+v", res)
	}
}

func TestSameEmailIsLimited(t *testing.T) {
	w := newWorld()
	w.users.add("alice", "alice@example.com", 0)
	for i := 0; i < 4; i++ {
		if err := w.svc.Request(context.Background(), "alice@example.com", "10.0.0.1"); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(w.mails.All()); n != 3 {
		t.Fatalf("メール %d 通", n)
	}
}

package verify_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"sns-api/internal/account/internal/core/verify"
	"sns-api/internal/shared/fake"

	"github.com/google/uuid"
)

// fakeEmails は、表の偽物。1行ずつ書き換えるだけで、決まりは持たない（決まりは verify.go にある）
type fakeEmails struct {
	mu       sync.Mutex
	users    map[uuid.UUID]*row
	verified map[string]uuid.UUID // 確認済みのメール → 持ち主
	pending  []*pend
}

type row struct {
	verify.User
	email string
}

type pend struct {
	hash    string
	userID  uuid.UUID
	email   string
	expires time.Time
	used    bool
}

func newFake() *fakeEmails {
	return &fakeEmails{users: map[uuid.UUID]*row{}, verified: map[string]uuid.UUID{}}
}

func (f *fakeEmails) add(name, verifiedEmail string) verify.User {
	u := verify.User{ID: uuid.New(), Name: name}
	f.users[u.ID] = &row{User: u}
	if verifiedEmail != "" {
		f.users[u.ID].email = verifiedEmail
		f.verified[verifiedEmail] = u.ID
	}
	return u
}

func (f *fakeEmails) OwnerOf(_ context.Context, email string) (verify.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.verified[email]
	if !ok {
		return verify.User{}, verify.ErrNotFound
	}
	return f.users[id].User, nil
}

func (f *fakeEmails) CreateVerification(_ context.Context, h []byte, userID uuid.UUID, email string, exp, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.pending {
		if p.userID == userID {
			p.used = true // その人の前の確認待ちは使えなくする
		}
	}
	f.pending = append(f.pending, &pend{hash: string(h), userID: userID, email: email, expires: exp})
	return nil
}

func (f *fakeEmails) Mine(_ context.Context, id uuid.UUID, now time.Time) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var pending string
	for _, p := range f.pending {
		if p.userID == id && !p.used && now.Before(p.expires) {
			pending = p.email
		}
	}
	return f.users[id].email, pending, nil
}

func (f *fakeEmails) Atomically(_ context.Context, fn func(verify.Tx) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(f)
}

func (f *fakeEmails) UseVerification(h []byte, id uuid.UUID, now time.Time) (string, bool, error) {
	for _, p := range f.pending {
		if p.hash == string(h) && p.userID == id && !p.used && now.Before(p.expires) {
			p.used = true
			return p.email, true, nil
		}
	}
	return "", false, nil
}

func (f *fakeEmails) SetEmail(id uuid.UUID, email string) error {
	if owner, ok := f.verified[email]; ok && owner != id {
		return verify.ErrEmailTaken
	}
	f.users[id].email = email
	f.verified[email] = id
	return nil
}

func (f *fakeEmails) ExpireVerifications(id uuid.UUID, _ time.Time) error {
	for _, p := range f.pending {
		if p.userID == id {
			p.used = true
		}
	}
	return nil
}

// passwords は、名前が表にいて、パスワードが right-password-1 の時だけ合う
type passwords struct{ emails *fakeEmails }

func (p passwords) Check(_ context.Context, name, pw string) (verify.User, bool, error) {
	for _, r := range p.emails.users {
		if r.Name == name {
			return r.User, pw == "right-password-1", nil
		}
	}
	return verify.User{}, false, nil
}

type world struct {
	emails *fakeEmails
	svc    *verify.Service
	clock  *fake.Clock
	mails  *fake.Mails
	logins *fake.Limiter
}

func newWorld() *world {
	w := &world{emails: newFake(), clock: fake.NewClock(), mails: &fake.Mails{}, logins: fake.NewLimiter(3)}
	w.svc = &verify.Service{Emails: w.emails, Mail: w.mails, Passwords: passwords{w.emails},
		MailLimit: fake.NewLimiter(3), LoginLimit: w.logins, Clock: w.clock, AppURL: "http://app.test", Async: func(f func()) { f() }}
	return w
}

var tokenRe = regexp.MustCompile(`#token=([A-Za-z0-9_-]+)`)

func lastToken(t *testing.T, w *world) string {
	t.Helper()
	mails := w.mails.All()
	for i := len(mails) - 1; i >= 0; i-- {
		if m := tokenRe.FindStringSubmatch(mails[i].Body); m != nil {
			return m[1]
		}
	}
	t.Fatalf("リンクのあるメールがない: %+v", mails)
	return ""
}

var ctx = context.Background()

func TestStartSendsLinkToNewEmail(t *testing.T) {
	w := newWorld()
	u := w.emails.add("alice", "")
	if err := w.svc.Start(ctx, u, " New@Example.com ", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	mails := w.mails.All()
	if len(mails) != 1 || mails[0].To != "new@example.com" || mails[0].Subject != "メールの確認" || !strings.Contains(mails[0].Body, "http://app.test/verify-email#token=") || !strings.Contains(mails[0].Body, "24時間以内") {
		t.Fatalf("メール: %+v", mails)
	}
}

func TestStartForSomeoneElsesVerifiedEmailOnlyNotifiesOwner(t *testing.T) {
	w := newWorld()
	w.emails.add("victim", "victim@example.com")
	eve := w.emails.add("eve", "")
	if err := w.svc.Start(ctx, eve, "victim@example.com", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	mails := w.mails.All()
	if len(mails) != 1 || mails[0].Subject != "このメールを使おうとした人がいます" || tokenRe.MatchString(mails[0].Body) {
		t.Fatalf("メール: %+v", mails)
	}
}

func TestStartForOwnVerifiedEmailSendsNothing(t *testing.T) {
	w := newWorld()
	u := w.emails.add("alice", "alice@example.com")
	if err := w.svc.Start(ctx, u, "alice@example.com", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if n := len(w.mails.All()); n != 0 {
		t.Fatalf("メール %d 通", n)
	}
}

func TestStartIsLimitedPerEmail(t *testing.T) {
	w := newWorld()
	u := w.emails.add("alice", "")
	for i := 0; i < 4; i++ {
		if err := w.svc.Start(ctx, u, "new@example.com", "10.0.0.1"); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(w.mails.All()); n != 3 {
		t.Fatalf("メール %d 通", n)
	}
}

func TestConfirmSetsEmailAndLinkWorksOnce(t *testing.T) {
	w := newWorld()
	u := w.emails.add("alice", "")
	w.svc.Start(ctx, u, "new@example.com", "10.0.0.1")
	token := lastToken(t, w)
	if err := w.svc.Confirm(ctx, u.ID, token); err != nil {
		t.Fatal(err)
	}
	if email, pending, _ := w.svc.Mine(ctx, u.ID); email != "new@example.com" || pending != "" {
		t.Fatalf("Mine: %q %q", email, pending)
	}
	if err := w.svc.Confirm(ctx, u.ID, token); !errors.Is(err, verify.ErrInvalid) {
		t.Fatalf("2回目: %v", err)
	}
}

func TestConfirmByAnotherUserIsInvalid(t *testing.T) {
	w := newWorld()
	u := w.emails.add("alice", "")
	other := w.emails.add("bob", "")
	w.svc.Start(ctx, u, "new@example.com", "10.0.0.1")
	if err := w.svc.Confirm(ctx, other.ID, lastToken(t, w)); !errors.Is(err, verify.ErrInvalid) {
		t.Fatalf("別の人: %v", err)
	}
}

func TestConfirmExpiresAfterTTL(t *testing.T) {
	w := newWorld()
	u := w.emails.add("alice", "")
	w.svc.Start(ctx, u, "new@example.com", "10.0.0.1")
	w.clock.Advance(verify.TTL + time.Minute)
	if err := w.svc.Confirm(ctx, u.ID, lastToken(t, w)); !errors.Is(err, verify.ErrInvalid) {
		t.Fatalf("期限後: %v", err)
	}
}

func TestConfirmWhenSomeoneElseVerifiedFirstIsTaken(t *testing.T) {
	w := newWorld()
	p := w.emails.add("p", "")
	q := w.emails.add("q", "")
	w.svc.Start(ctx, p, "shared@example.com", "10.0.0.1")
	tp := lastToken(t, w)
	w.svc.Start(ctx, q, "shared@example.com", "10.0.0.2")
	tq := lastToken(t, w)
	if err := w.svc.Confirm(ctx, p.ID, tp); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Confirm(ctx, q.ID, tq); !errors.Is(err, verify.ErrEmailTaken) {
		t.Fatalf("後から: %v", err)
	}
}

func TestChangeReaskingInvalidatesOldLink(t *testing.T) {
	w := newWorld()
	alice := w.emails.add("alice", "old@example.com")
	if err := w.svc.Change(ctx, alice, "typo@exampel.com", "right-password-1", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	typo := lastToken(t, w)
	if err := w.svc.Change(ctx, alice, "fixed@example.com", "right-password-1", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Confirm(ctx, alice.ID, typo); !errors.Is(err, verify.ErrInvalid) {
		t.Fatalf("打ち間違えた方: %v", err)
	}
	if _, pending, _ := w.svc.Mine(ctx, alice.ID); pending != "fixed@example.com" {
		t.Fatalf("pending: %q", pending)
	}
	var toOld int
	for _, m := range w.mails.All() {
		if m.To == "old@example.com" && m.Subject == "メールの変更が頼まれました" {
			toOld++
		}
	}
	if toOld != 2 {
		t.Fatalf("古いメールへの知らせ %d 通", toOld)
	}
}

func TestChangeWithWrongPasswordIsRefused(t *testing.T) {
	w := newWorld()
	alice := w.emails.add("alice", "old@example.com")
	if err := w.svc.Change(ctx, alice, "evil@attacker.test", "wrong", "10.0.0.1"); !errors.Is(err, verify.ErrWrongPassword) {
		t.Fatalf("err: %v", err)
	}
	if n := len(w.mails.All()); n != 0 {
		t.Fatalf("メール %d 通", n)
	}
}

func TestChangeIsLimitedLikeLogin(t *testing.T) {
	w := newWorld()
	alice := w.emails.add("alice", "old@example.com")
	var tooMany *verify.TooManyError
	for i := 0; i < 4; i++ {
		err := w.svc.Change(ctx, alice, "evil@attacker.test", "wrong", "10.0.0.1")
		if i < 3 && !errors.Is(err, verify.ErrWrongPassword) || i == 3 && !errors.As(err, &tooMany) {
			t.Fatalf("%d回目: %v", i+1, err)
		}
	}
	if tooMany.Wait <= 0 {
		t.Fatalf("待ち時間: %v", tooMany.Wait)
	}
}

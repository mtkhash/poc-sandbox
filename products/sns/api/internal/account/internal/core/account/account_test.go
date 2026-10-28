package account_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/token"
	"sns-api/internal/shared/fake"

	"github.com/google/uuid"
)

// fakeDB は、表の偽物。リフレッシュトークンの鎖の決まり（使用済みの再利用で鎖ごと止める）は account.go にあり、ここは1行ずつ書き換えるだけ
type fakeDB struct {
	mu       sync.Mutex
	users    map[string]account.Me // 名前 → 利用者
	hashes   map[string]string     // 名前 → パスワードのハッシュ
	gen      map[uuid.UUID]int
	rows     map[string]*account.Refresh
	rowChain map[string]uuid.UUID
	chains   int
}

func newDB() *fakeDB {
	return &fakeDB{users: map[string]account.Me{}, hashes: map[string]string{}, gen: map[uuid.UUID]int{}, rows: map[string]*account.Refresh{}}
}

func (f *fakeDB) Create(_ context.Context, name, display, hash string) (account.Me, error) {
	if _, ok := f.users[name]; ok {
		return account.Me{}, account.ErrNameTaken
	}
	u := account.Me{ID: uuid.New(), Name: name, DisplayName: display}
	f.users[name], f.hashes[name] = u, hash
	return u, nil
}

func (f *fakeDB) Generation(_ context.Context, id uuid.UUID) (int, error) { return f.gen[id], nil }

func (f *fakeDB) Create2(hash []byte, userID, family uuid.UUID, exp time.Time) {
	f.rows[string(hash)] = &account.Refresh{UserID: userID, Family: family, Expires: exp}
}

// Sessions
type sessions struct{ *fakeDB }

func (s sessions) Create(_ context.Context, h []byte, userID, family uuid.UUID, exp time.Time) error {
	s.Create2(h, userID, family, exp)
	return nil
}

func (s sessions) RevokeChainOf(_ context.Context, h []byte) error {
	if r, ok := s.rows[string(h)]; ok {
		for _, x := range s.rows {
			if x.Family == r.Family {
				x.Revoked = true
			}
		}
	}
	return nil
}

func (s sessions) Atomically(_ context.Context, fn func(account.SessionTx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(s.fakeDB)
}

func (f *fakeDB) Find(h []byte) (account.Refresh, bool, error) {
	r, ok := f.rows[string(h)]
	if !ok {
		return account.Refresh{}, false, nil
	}
	return *r, true, nil
}

func (f *fakeDB) RevokeChain(family uuid.UUID, _ time.Time) error {
	f.chains++
	for _, r := range f.rows {
		if r.Family == family {
			r.Revoked = true
		}
	}
	return nil
}

func (f *fakeDB) Use(h []byte, _ time.Time) error { f.rows[string(h)].Used = true; return nil }

func (f *fakeDB) Insert(h []byte, userID, family uuid.UUID, exp time.Time) error {
	f.Create2(h, userID, family, exp)
	return nil
}

func (f *fakeDB) User(id uuid.UUID) (account.User, error) {
	for _, u := range f.users {
		if u.ID == id {
			return account.User{ID: u.ID, Name: u.Name}, nil
		}
	}
	return account.User{}, account.ErrNotFound
}

type passwords struct{ db *fakeDB }

func (p passwords) Hash(pw string) (string, error) {
	if len(pw) > 72 {
		return "", account.ErrPasswordTooLong
	}
	return "h:" + pw, nil
}

func (p passwords) Check(_ context.Context, name, pw string) (account.User, bool, error) {
	u, ok := p.db.users[name]
	return account.User{ID: u.ID, Name: u.Name}, ok && p.db.hashes[name] == "h:"+pw, nil
}

type tokens struct{ trusted string }

func (tokens) Access(u account.User, gen int) (string, error) { return "access:" + u.Name, nil }
func (tokens) Device(name string) (string, error)             { return "device:" + name, nil }
func (t tokens) Trusted(d *string, name string) bool          { return d != nil && *d == t.trusted+name }
func (tokens) AccessTTL() time.Duration                       { return 5 * time.Minute }
func (tokens) Ticket(u account.User) (string, error) {
	return "ticket:" + u.ID.String() + ":" + u.Name, nil
}
func (tokens) TicketTTL() time.Duration { return 5 * time.Minute }
func (tokens) ParseTicket(raw string) (account.User, bool) {
	rest, ok := strings.CutPrefix(raw, "ticket:")
	if !ok || len(rest) < 38 {
		return account.User{}, false
	}
	id, err := uuid.Parse(rest[:36])
	return account.User{ID: id, Name: rest[37:]}, err == nil
}

// fakeMFA は、有効にした人の ID と、通すコードを持つ
type fakeMFA struct {
	on   map[uuid.UUID]bool
	code string
}

func (f *fakeMFA) Enabled(_ context.Context, id uuid.UUID) (bool, error) { return f.on[id], nil }
func (f *fakeMFA) Check(_ context.Context, id uuid.UUID, code string) (bool, error) {
	return f.on[id] && code == f.code, nil
}

// limiter は、続けて max 回まで通し、その後は wait を返す。trusted の時に渡された印も覚える
type limiter struct {
	max, n  int
	trusted []bool
	keys    []string
}

func (l *limiter) Allow(_ context.Context, key, _ string, trusted bool) (time.Duration, error) {
	l.keys = append(l.keys, key)
	l.n++
	l.trusted = append(l.trusted, trusted)
	if l.n > l.max {
		return 90 * time.Second, nil
	}
	return 0, nil
}

type emails struct{ started []string }

func (e *emails) Start(_ context.Context, u account.User, email, _ string) error {
	e.started = append(e.started, u.Name+":"+email)
	return nil
}

type world struct {
	db      *fakeDB
	svc     *account.Service
	clock   *fake.Clock
	limiter *limiter
	emails  *emails
	pwned   *fake.Pwned
}

func newWorld() *world {
	w := &world{db: newDB(), clock: fake.NewClock(), limiter: &limiter{max: 100}, emails: &emails{}, pwned: &fake.Pwned{}}
	w.svc = &account.Service{Users: w.db, Sessions: sessions{w.db}, Passwords: passwords{w.db}, Pwned: w.pwned, Limiter: w.limiter,
		Tokens: tokens{trusted: "device:"}, Emails: w.emails, Clock: w.clock, RefreshTTL: 7 * 24 * time.Hour}
	return w
}

var ctx = context.Background()

func (w *world) register(t *testing.T, name string) account.Me {
	t.Helper()
	u, err := w.svc.Register(ctx, account.NewUser{Name: name, DisplayName: name, Password: name + " counts the lanterns"}, "10.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestRegisterRefusesBreachedPasswordBeforeCreating(t *testing.T) {
	w := newWorld()
	w.pwned.Breach("password123456")
	_, err := w.svc.Register(ctx, account.NewUser{Name: "alice", DisplayName: "A", Password: "password123456"}, "10.0.0.1")
	var breached *account.BreachedError
	if !errors.As(err, &breached) || breached.Seen != 1234 {
		t.Fatalf("err: %v", err)
	}
	if len(w.db.users) != 0 {
		t.Fatal("断った登録で利用者ができた")
	}
}

func TestRegisterSkipsBreachCheckWhenNotConfigured(t *testing.T) {
	w := newWorld()
	w.svc.Pwned = nil
	if _, err := w.svc.Register(ctx, account.NewUser{Name: "alice", DisplayName: "A", Password: "password123456"}, "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterTooLongAndNameTaken(t *testing.T) {
	w := newWorld()
	long := string(make([]byte, 80))
	if _, err := w.svc.Register(ctx, account.NewUser{Name: "bob", DisplayName: "B", Password: long}, "10.0.0.1"); !errors.Is(err, account.ErrPasswordTooLong) {
		t.Fatalf("長い: %v", err)
	}
	w.register(t, "alice")
	if _, err := w.svc.Register(ctx, account.NewUser{Name: "alice", DisplayName: "A2", Password: "another long password"}, "10.0.0.1"); !errors.Is(err, account.ErrNameTaken) {
		t.Fatalf("重複: %v", err)
	}
}

func TestRegisterStartsEmailVerificationOnlyWhenGiven(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	if len(w.emails.started) != 0 {
		t.Fatalf("メールなしで確認を始めた: %v", w.emails.started)
	}
	email := "bob@example.com"
	w.svc.Register(ctx, account.NewUser{Name: "bob", DisplayName: "B", Password: "bob counts the lanterns", Email: &email}, "10.0.0.1")
	if len(w.emails.started) != 1 || w.emails.started[0] != "bob:bob@example.com" {
		t.Fatalf("確認: %v", w.emails.started)
	}
}

func TestLoginIssuesPairAndDeviceMark(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	pair, err := w.svc.Login(ctx, "alice", "alice counts the lanterns", nil, "10.0.0.1")
	if err != nil || pair.Access != "access:alice" || pair.Refresh == "" || pair.Device == nil || *pair.Device != "device:alice" || pair.ExpiresIn != 300 {
		t.Fatalf("%+v %v", pair, err)
	}
}

func TestLoginWrongPasswordOrUnknownNameIsTheSame(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	for _, name := range []string{"alice", "nobody"} {
		if _, err := w.svc.Login(ctx, name, "wrong", nil, "10.0.0.1"); !errors.Is(err, account.ErrBadCredentials) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestLoginIsLimitedBeforeCheckingPassword(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	w.limiter.max = 0
	_, err := w.svc.Login(ctx, "alice", "alice counts the lanterns", nil, "10.0.0.1") // 正しいパスワードでも
	var tooMany *account.TooManyError
	if !errors.As(err, &tooMany) || tooMany.Wait != 90*time.Second {
		t.Fatalf("err: %v", err)
	}
	if len(w.db.rows) != 0 {
		t.Fatal("断ったのにセッションができた")
	}
}

func TestLoginPassesTrustedDeviceToLimiter(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	mark := "device:alice"
	w.svc.Login(ctx, "alice", "alice counts the lanterns", &mark, "10.0.0.1")
	other := "device:bob"
	w.svc.Login(ctx, "alice", "alice counts the lanterns", &other, "10.0.0.1")
	if len(w.limiter.trusted) != 2 || !w.limiter.trusted[0] || w.limiter.trusted[1] {
		t.Fatalf("trusted: %v", w.limiter.trusted)
	}
}

func TestRefreshReplacesTokenAndOldOneIsUsedUp(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	first, _ := w.svc.Login(ctx, "alice", "alice counts the lanterns", nil, "10.0.0.1")
	second, err := w.svc.Refresh(ctx, first.Refresh)
	if err != nil || second.Refresh == first.Refresh || second.Access != "access:alice" || second.Device != nil {
		t.Fatalf("%+v %v", second, err)
	}
	if !w.db.rows[string(token.Hash(first.Refresh))].Used {
		t.Fatal("古いトークンが使用済みになっていない")
	}
}

func TestReusingAUsedRefreshTokenStopsTheWholeChain(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	first, _ := w.svc.Login(ctx, "alice", "alice counts the lanterns", nil, "10.0.0.1")
	second, _ := w.svc.Refresh(ctx, first.Refresh)
	if _, err := w.svc.Refresh(ctx, first.Refresh); !errors.Is(err, account.ErrRefreshInvalid) {
		t.Fatalf("再利用: %v", err)
	}
	if w.db.chains != 1 {
		t.Fatalf("鎖を止めた回数: %d", w.db.chains)
	}
	if _, err := w.svc.Refresh(ctx, second.Refresh); !errors.Is(err, account.ErrRefreshInvalid) {
		t.Fatalf("新しい方も止まっているはず: %v", err)
	}
}

func TestRefreshRejectsUnknownExpiredAndRevoked(t *testing.T) {
	w := newWorld()
	w.register(t, "alice")
	if _, err := w.svc.Refresh(ctx, "unknown"); !errors.Is(err, account.ErrRefreshInvalid) {
		t.Fatalf("知らない: %v", err)
	}
	p, _ := w.svc.Login(ctx, "alice", "alice counts the lanterns", nil, "10.0.0.1")
	w.clock.Advance(8 * 24 * time.Hour)
	if _, err := w.svc.Refresh(ctx, p.Refresh); !errors.Is(err, account.ErrRefreshInvalid) {
		t.Fatalf("期限切れ: %v", err)
	}
	p2, _ := w.svc.Session(ctx, account.User{ID: w.db.users["alice"].ID, Name: "alice"})
	if err := w.svc.Revoke(ctx, p2.Refresh); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Refresh(ctx, p2.Refresh); !errors.Is(err, account.ErrRefreshInvalid) {
		t.Fatalf("取り消し済み: %v", err)
	}
	if w.db.chains != 0 {
		t.Fatalf("取り消し済みの再利用で鎖を止め直した: %d", w.db.chains)
	}
}

func TestLoginWithMFA(t *testing.T) {
	w := newWorld()
	alice := w.register(t, "alice")
	bob := w.register(t, "bob")
	w.svc.MFA = &fakeMFA{on: map[uuid.UUID]bool{alice.ID: true}, code: "123456"}

	// 有効にしていない人は、これまでどおりパスワードだけで入れる
	if _, err := w.svc.Login(ctx, "bob", "bob counts the lanterns", nil, "10.0.0.1"); err != nil {
		t.Fatalf("bob: %v", err)
	}

	// 有効にした人は、パスワードが合っても、トークンの代わりに切符を受け取る
	pair, err := w.svc.Login(ctx, "alice", "alice counts the lanterns", nil, "10.0.0.1")
	var need *account.MFARequiredError
	if !errors.As(err, &need) || pair.Access != "" || pair.Refresh != "" {
		t.Fatalf("切符になる: %v %+v", err, pair)
	}
	// 違うパスワードは、今までどおり 2 段目に進ませない
	if _, err := w.svc.Login(ctx, "alice", "wrong", nil, "10.0.0.1"); !errors.Is(err, account.ErrBadCredentials) {
		t.Fatalf("パスワード違い: %v", err)
	}
	// コードが違えば断る・合えばトークンと端末の印
	if _, err := w.svc.LoginMFA(ctx, need.Ticket, "000000", "10.0.0.1"); !errors.Is(err, account.ErrBadCode) {
		t.Fatalf("コード違い: %v", err)
	}
	got, err := w.svc.LoginMFA(ctx, need.Ticket, "123456", "10.0.0.1")
	if err != nil || got.Access != "access:alice" || got.Refresh == "" || got.Device == nil {
		t.Fatalf("2 段目: %v %+v", err, got)
	}
	// Google など、パスワード以外の最初の要素で入る人も、同じ Admit を通る（day38 ステップ6）
	if _, err := w.svc.Admit(ctx, account.User{ID: alice.ID, Name: "alice"}); !errors.As(err, &need) {
		t.Fatalf("Admit も切符: %v", err)
	}
	if p, err := w.svc.Admit(ctx, account.User{ID: bob.ID, Name: "bob"}); err != nil || p.Access == "" {
		t.Fatalf("有効にしていない人は入れる: %v", err)
	}
	// 切符が壊れていれば断る
	if _, err := w.svc.LoginMFA(ctx, "garbage", "123456", "10.0.0.1"); !errors.Is(err, account.ErrTicketInvalid) {
		t.Fatalf("壊れた切符: %v", err)
	}
	// 2 段目の回数は、切符の持ち主ごとの別のバケツ（mfa:名前）で数える
	if k := w.limiter.keys[len(w.limiter.keys)-1]; k != "mfa:alice" { // 壊れた切符は数えないので、最後は 2 段目の成功の分
		t.Fatalf("バケツのキー: %q", k)
	}
}

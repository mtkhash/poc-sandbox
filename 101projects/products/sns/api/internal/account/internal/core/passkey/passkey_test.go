package passkey

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

type chal struct {
	kind    string
	user    *uuid.UUID
	expires time.Time
}

type store struct {
	ch    map[uuid.UUID]chal
	keys  map[string]Passkey
	owner map[string]User
	used  []string
}

func newStore() *store {
	return &store{ch: map[uuid.UUID]chal{}, keys: map[string]Passkey{}, owner: map[string]User{}}
}
func (s *store) SaveChallenge(_ context.Context, id uuid.UUID, kind string, u *uuid.UUID, _ []byte, exp, _ time.Time) error {
	s.ch[id] = chal{kind, u, exp}
	return nil
}
func (s *store) TakeChallenge(_ context.Context, id uuid.UUID, kind string, now time.Time) (*uuid.UUID, []byte, bool, error) {
	c, ok := s.ch[id]
	delete(s.ch, id)
	if !ok || c.kind != kind || !now.Before(c.expires) {
		return nil, nil, false, nil
	}
	return c.user, []byte("{}"), true, nil
}
func (s *store) Add(_ context.Context, p Passkey, u uuid.UUID, _ time.Time) error {
	s.keys[string(p.ID)] = p
	s.owner[string(p.ID)] = User{ID: u}
	return nil
}
func (s *store) List(_ context.Context, u uuid.UUID) ([]Passkey, error) {
	var out []Passkey
	for k, p := range s.keys {
		if s.owner[k].ID == u {
			out = append(out, p)
		}
	}
	return out, nil
}
func (s *store) ByCredential(_ context.Context, id []byte) (User, Passkey, bool, error) {
	p, ok := s.keys[string(id)]
	return User{ID: s.owner[string(id)].ID, Name: "alice"}, p, ok, nil
}
func (s *store) Update(_ context.Context, id, _ []byte, _ time.Time) error {
	s.used = append(s.used, string(id))
	return nil
}
func (s *store) Delete(_ context.Context, u uuid.UUID, id []byte) (bool, error) {
	if s.owner[string(id)].ID != u {
		return false, nil
	}
	delete(s.keys, string(id))
	return true, nil
}

// ceremony は、署名の確かめを偽物にする。next の結果をそのまま返す
type ceremony struct {
	finishErr error
	cloned    bool
	n         int
}

func (c *ceremony) BeginRegistration(User, [][]byte) ([]byte, []byte, error) {
	return []byte(`{}`), []byte(`{}`), nil
}
func (c *ceremony) FinishRegistration(User, []byte, []byte) ([]byte, []byte, error) {
	c.n++
	return []byte{byte(c.n)}, []byte(`{}`), c.finishErr
}
func (c *ceremony) BeginLogin() ([]byte, []byte, error) { return []byte(`{}`), []byte(`{}`), nil }
func (c *ceremony) FinishLogin(_, _ []byte, lookup func([]byte) (User, []byte, error)) (Result, error) {
	u, blob, err := lookup([]byte{1})
	if err != nil {
		return Result{}, err
	}
	return Result{User: u, CredID: []byte{1}, Blob: blob, Cloned: c.cloned}, c.finishErr
}

type pw struct{}

func (pw) Check(_ context.Context, _, p string) (bool, error) { return p == "right", nil }

type lim struct{ wait time.Duration }

func (l lim) Allow(context.Context, string, string) (time.Duration, error) { return l.wait, nil }

type sess struct{ opened []string }

func (s *sess) Open(_ context.Context, u User) (Tokens, error) {
	s.opened = append(s.opened, u.Name)
	return Tokens{Access: "a"}, nil
}

func world() (*Service, *store, *ceremony, *sess, *clock) {
	st, ce, se, ck := newStore(), &ceremony{}, &sess{}, &clock{time.Unix(1_700_000_000, 0)}
	return &Service{Store: st, Ceremony: ce, Passwords: pw{}, Limiter: lim{}, Sessions: se, Clock: ck}, st, ce, se, ck
}

var ctx = context.Background()
var alice = User{ID: uuid.New(), Name: "alice"}

func TestRegisterNeedsPasswordAndOwnChallenge(t *testing.T) {
	s, _, _, _, _ := world()
	if _, _, err := s.Begin(ctx, alice, "wrong", "ip"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("パスワード違い: %v", err)
	}
	id, _, err := s.Begin(ctx, alice, "right", "ip")
	if err != nil {
		t.Fatal(err)
	}
	// 別の人は、他人が始めた登録のチャレンジを使えない（取った時点で消える）
	if _, err := s.Finish(ctx, User{ID: uuid.New(), Name: "mallory"}, id, nil, "x"); !errors.Is(err, ErrChallenge) {
		t.Fatalf("他人のチャレンジ: %v", err)
	}
	if _, err := s.Finish(ctx, alice, id, nil, "x"); !errors.Is(err, ErrChallenge) {
		t.Fatalf("取られたチャレンジは使えない: %v", err)
	}
	id, _, _ = s.Begin(ctx, alice, "right", "ip")
	if p, err := s.Finish(ctx, alice, id, nil, "MacBook"); err != nil || p.Name != "MacBook" {
		t.Fatalf("登録: %v", err)
	}
	if _, err := s.Finish(ctx, alice, id, nil, "again"); !errors.Is(err, ErrChallenge) {
		t.Fatalf("1 回きり: %v", err)
	}
}

func TestChallengeExpires(t *testing.T) {
	s, _, _, _, ck := world()
	id, _, _ := s.Begin(ctx, alice, "right", "ip")
	ck.t = ck.t.Add(ChallengeTTL)
	if _, err := s.Finish(ctx, alice, id, nil, "x"); !errors.Is(err, ErrChallenge) {
		t.Fatalf("5 分たったら使えない: %v", err)
	}
}

func TestLimitPerUser(t *testing.T) {
	s, _, _, _, _ := world()
	for range MaxPerUser {
		id, _, err := s.Begin(ctx, alice, "right", "ip")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Finish(ctx, alice, id, nil, "k"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Begin(ctx, alice, "right", "ip"); !errors.Is(err, ErrLimit) {
		t.Fatalf("11 個目: %v", err)
	}
}

func TestLogin(t *testing.T) {
	s, _, ce, se, _ := world()
	id, _, _ := s.Begin(ctx, alice, "right", "ip")
	s.Finish(ctx, alice, id, nil, "k")

	lid, _, _ := s.LoginBegin(ctx, "ip")
	if tk, err := s.LoginFinish(ctx, lid, nil, "ip"); err != nil || tk.Access != "a" || se.opened[0] != "alice" {
		t.Fatalf("ログイン: %v %v", err, se.opened)
	}
	if _, err := s.LoginFinish(ctx, lid, nil, "ip"); !errors.Is(err, ErrChallenge) {
		t.Fatalf("同じチャレンジの 2 回目: %v", err)
	}
	// 署名の回数が増えていない（複製の疑い）
	ce.cloned = true
	lid, _, _ = s.LoginBegin(ctx, "ip")
	if _, err := s.LoginFinish(ctx, lid, nil, "ip"); !errors.Is(err, ErrCloned) {
		t.Fatalf("複製: %v", err)
	}
	// 署名が合わない
	ce.cloned, ce.finishErr = false, errors.New("bad signature")
	lid, _, _ = s.LoginBegin(ctx, "ip")
	if _, err := s.LoginFinish(ctx, lid, nil, "ip"); !errors.Is(err, ErrFailed) {
		t.Fatalf("署名違い: %v", err)
	}
	if len(se.opened) != 1 {
		t.Fatalf("トークンを渡したのは 1 回だけ: %v", se.opened)
	}
}

func TestRemove(t *testing.T) {
	s, st, _, _, _ := world()
	id, _, _ := s.Begin(ctx, alice, "right", "ip")
	p, _ := s.Finish(ctx, alice, id, nil, "k")
	if err := s.Remove(ctx, alice, p.ID, "wrong", "ip"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("パスワード違い: %v", err)
	}
	if err := s.Remove(ctx, User{ID: uuid.New(), Name: "mallory"}, p.ID, "right", "ip"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("他人のパスキー: %v", err)
	}
	if err := s.Remove(ctx, alice, p.ID, "right", "ip"); err != nil || len(st.keys) != 0 {
		t.Fatalf("消す: %v", err)
	}
}

func TestTooMany(t *testing.T) {
	s, _, _, _, _ := world()
	s.Limiter = lim{wait: time.Minute}
	var many *TooManyError
	if _, _, err := s.LoginBegin(ctx, "ip"); !errors.As(err, &many) {
		t.Fatalf("429: %v", err)
	}
}

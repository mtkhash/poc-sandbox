// Package conformance は、3つの構造に同じ振る舞いを確かめさせる共通のテストと、外の相手の偽物。
// 偽物（時計・回数の制限・漏えい済み・メール）は、どの構造でも同じ形のインターフェース（Now・Allow・Count・Send）で渡せる。
// 構造ごとに違うのは、表の偽物（World.AddUser・State の裏）だけ。
package conformance

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

const AppURL = "http://app.test"

type Outcome int

const (
	OK Outcome = iota
	Invalid
	Breached
)

type Mail struct{ To, Subject, Body string }

type State struct {
	PasswordHash  string
	Generation    int
	ActiveAPIKeys int
	ActiveRefresh int
}

// World は、1つの構造を、同じ形で操作するための窓口
type World struct {
	Request func(ctx context.Context, email, ip string) error
	Confirm func(ctx context.Context, token, password string) (Outcome, error)
	AddUser func(name, email string, apiKeys int) string // 表に人を入れる（偽物の中身を作る）
	State   func(id string) State
	Clock   *Clock
	Pwned   *Pwned
	Mails   *Mails
}

type Clock struct {
	mu sync.Mutex
	t  time.Time
}

func NewClock() *Clock { return &Clock{t: time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)} }
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type Pwned struct {
	mu  sync.Mutex
	set map[string]int
}

func (p *Pwned) Breach(pw string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.set == nil {
		p.set = map[string]int{}
	}
	p.set[pw] = 1234
}
func (p *Pwned) Count(_ context.Context, pw string) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.set[pw], nil
}

// Limiter は、同じ宛先に max 回まで通す（本物は loginLimiter）
type Limiter struct {
	mu    sync.Mutex
	max   int
	count map[string]int
}

func NewLimiter(max int) *Limiter { return &Limiter{max: max, count: map[string]int{}} }
func (l *Limiter) Allow(_ context.Context, email, _ string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.count[email]++
	return l.count[email] <= l.max, nil
}

type Mails struct {
	mu   sync.Mutex
	list []Mail
}

func (m *Mails) Send(to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = append(m.list, Mail{to, subject, body})
	return nil
}
func (m *Mails) All() []Mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Mail(nil), m.list...)
}

var tokenRe = regexp.MustCompile(`#token=([A-Za-z0-9_-]+)`)

func Run(t *testing.T, newWorld func() *World) {
	ctx := context.Background()
	// reset は、リセットを頼んで、メールからトークンを取り出す
	reset := func(t *testing.T, w *World, email string) string {
		t.Helper()
		if err := w.Request(ctx, email, "10.0.0.1"); err != nil {
			t.Fatal(err)
		}
		mails := w.Mails.All()
		m := tokenRe.FindStringSubmatch(mails[len(mails)-1].Body)
		if m == nil {
			t.Fatalf("メールにリンクがない: %q", mails[len(mails)-1].Body)
		}
		return m[1]
	}

	t.Run("いない人には何も送らず、エラーにもしない", func(t *testing.T) {
		w := newWorld()
		if err := w.Request(ctx, "nobody@example.com", "10.0.0.1"); err != nil {
			t.Fatal(err)
		}
		if n := len(w.Mails.All()); n != 0 {
			t.Fatalf("メール %d 通", n)
		}
	})
	t.Run("いる人には、設定の宛先のリンクを送る", func(t *testing.T) {
		w := newWorld()
		w.AddUser("alice", "alice@example.com", 0)
		if err := w.Request(ctx, " Alice@Example.com ", "10.0.0.1"); err != nil {
			t.Fatal(err)
		}
		mails := w.Mails.All()
		if len(mails) != 1 || mails[0].To != "alice@example.com" || !strings.Contains(mails[0].Body, AppURL+"/reset/confirm#token=") {
			t.Fatalf("メール: %+v", mails)
		}
	})
	t.Run("確定すると、パスワードを替え、世代を進め、ログインと API キーを止め、知らせる", func(t *testing.T) {
		w := newWorld()
		id := w.AddUser("alice", "alice@example.com", 2)
		token := reset(t, w, "alice@example.com")
		out, err := w.Confirm(ctx, token, "new-password-123")
		if err != nil || out != OK {
			t.Fatalf("out=%v err=%v", out, err)
		}
		st := w.State(id)
		if st.PasswordHash == "" || st.PasswordHash == "old-hash" || st.Generation != 1 || st.ActiveAPIKeys != 0 || st.ActiveRefresh != 0 {
			t.Fatalf("state: %+v", st)
		}
		mails := w.Mails.All()
		if len(mails) != 2 || !strings.Contains(mails[1].Body, "API キー 2 個") {
			t.Fatalf("メール: %+v", mails)
		}
	})
	t.Run("リンクは1回だけ", func(t *testing.T) {
		w := newWorld()
		w.AddUser("alice", "alice@example.com", 0)
		token := reset(t, w, "alice@example.com")
		w.Confirm(ctx, token, "new-password-123")
		if out, _ := w.Confirm(ctx, token, "another-password-1"); out != Invalid {
			t.Fatalf("2回目: %v", out)
		}
	})
	t.Run("期限（30分）を過ぎたら使えない", func(t *testing.T) {
		w := newWorld()
		w.AddUser("alice", "alice@example.com", 0)
		token := reset(t, w, "alice@example.com")
		w.Clock.Advance(31 * time.Minute)
		if out, _ := w.Confirm(ctx, token, "new-password-123"); out != Invalid {
			t.Fatalf("期限後: %v", out)
		}
	})
	t.Run("漏えい済みのパスワードは断り、リンクは使えるまま", func(t *testing.T) {
		w := newWorld()
		w.AddUser("alice", "alice@example.com", 0)
		w.Pwned.Breach("password123456")
		token := reset(t, w, "alice@example.com")
		if out, _ := w.Confirm(ctx, token, "password123456"); out != Breached {
			t.Fatalf("漏えい済み: %v", out)
		}
		if out, _ := w.Confirm(ctx, token, "new-password-123"); out != OK {
			t.Fatalf("あとで別のパスワード: %v", out)
		}
	})
	t.Run("同じ宛先に4回頼んでも、メールは3通まで", func(t *testing.T) {
		w := newWorld()
		w.AddUser("alice", "alice@example.com", 0)
		for i := 0; i < 4; i++ {
			if err := w.Request(ctx, "alice@example.com", "10.0.0.1"); err != nil {
				t.Fatal(err)
			}
		}
		if n := len(w.Mails.All()); n != 3 {
			t.Fatalf("メール %d 通", n)
		}
	})
}

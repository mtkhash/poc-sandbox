// Package fake は、core のテストで使う、外の相手の偽物（day35）。
// 時計・回数の制限・漏えい済み・メールは、どの機能でも同じ形（Now・Allow・Count・Send）のインターフェースで渡す。
package fake

import (
	"context"
	"sync"
	"time"
)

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

// Limiter は、同じ key に max 回まで通し、その後は wait を返す
type Limiter struct {
	mu    sync.Mutex
	max   int
	Wait  time.Duration
	count map[string]int
}

func NewLimiter(max int) *Limiter {
	return &Limiter{max: max, Wait: time.Minute, count: map[string]int{}}
}

func (l *Limiter) Allow(_ context.Context, key, _ string) (time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.count[key]++
	if l.count[key] > l.max {
		return l.Wait, nil
	}
	return 0, nil
}

type Mail struct{ To, Subject, Body string }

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

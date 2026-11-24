package main

import (
	"context"
	"errors"
	"sns-api/internal/account"
	"testing"
	"time"

	"github.com/google/uuid"
)

// 世代の覚え（day64 ステップ4）

type fakeGens struct {
	gen   int
	err   error
	calls int
}

func (f *fakeGens) lookup(context.Context, uuid.UUID) (int, error) {
	f.calls++
	return f.gen, f.err
}

func testCache(ttl, stale time.Duration) (*genCache, *time.Time) {
	c := newGenCache(ttl, stale)
	t := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	if c != nil {
		c.now = func() time.Time { return t }
	}
	return c, &t
}

func TestGenCacheOffByDefault(t *testing.T) {
	if newGenCache(0, 0) != nil {
		t.Fatal("0・0 なら作らない")
	}
	f := &fakeGens{gen: 1}
	p := principal{id: uuid.New(), gen: 1}
	for range 3 {
		if err := checkGeneration(context.Background(), nil, f.lookup, p, true); err != nil {
			t.Fatal(err)
		}
	}
	if f.calls != 3 {
		t.Fatalf("覚えなしなら毎回引く: %d", f.calls)
	}
}

func TestGenCacheTTL(t *testing.T) {
	c, now := testCache(5*time.Second, 0)
	f := &fakeGens{gen: 1}
	p := principal{id: uuid.New(), gen: 1}
	ctx := context.Background()
	for range 3 {
		if err := checkGeneration(ctx, c, f.lookup, p, true); err != nil {
			t.Fatal(err)
		}
	}
	if f.calls != 1 {
		t.Fatalf("ttl の内は1回だけ引く: %d", f.calls)
	}
	// ほかの台で世代を進めても、ttl の内は古いトークンが通る
	f.gen = 2
	if err := checkGeneration(ctx, c, f.lookup, p, true); err != nil {
		t.Fatalf("ttl の内は覚えのまま: %v", err)
	}
	*now = now.Add(5 * time.Second)
	if err := checkGeneration(ctx, c, f.lookup, p, true); !errors.Is(err, errTokenInvalid) {
		t.Fatalf("ttl が過ぎたら引き直して断る: %v", err)
	}
}

func TestGenCacheClear(t *testing.T) {
	c, _ := testCache(time.Minute, 0)
	f := &fakeGens{gen: 1}
	p := principal{id: uuid.New(), gen: 1}
	ctx := context.Background()
	_ = checkGeneration(ctx, c, f.lookup, p, true)
	f.gen = 2
	c.clear()
	if err := checkGeneration(ctx, c, f.lookup, p, true); !errors.Is(err, errTokenInvalid) {
		t.Fatalf("この台で進めたら、すぐ断る: %v", err)
	}
}

func TestGenCacheStale(t *testing.T) {
	c, now := testCache(0, 5*time.Minute)
	f := &fakeGens{gen: 1}
	p := principal{id: uuid.New(), gen: 1}
	ctx := context.Background()
	if err := checkGeneration(ctx, c, f.lookup, p, true); err != nil {
		t.Fatal(err)
	}
	down := errors.New("lookup db: no such host")
	f.err = down
	if err := checkGeneration(ctx, c, f.lookup, p, true); err != nil {
		t.Fatalf("読み取りは覚えで通す: %v", err)
	}
	if err := checkGeneration(ctx, c, f.lookup, p, false); !errors.Is(err, down) {
		t.Fatalf("書き込みは DB のエラーのまま: %v", err)
	}
	if err := checkGeneration(ctx, c, f.lookup, principal{id: p.id, gen: 0}, true); !errors.Is(err, errTokenInvalid) {
		t.Fatalf("覚えと違う世代は断る: %v", err)
	}
	if err := checkGeneration(ctx, c, f.lookup, principal{id: uuid.New(), gen: 1}, true); !errors.Is(err, down) {
		t.Fatalf("覚えていない人は DB のエラーのまま: %v", err)
	}
	*now = now.Add(5 * time.Minute)
	if err := checkGeneration(ctx, c, f.lookup, p, true); !errors.Is(err, down) {
		t.Fatalf("stale が過ぎたら使わない: %v", err)
	}
}

func TestGenCacheUserGone(t *testing.T) {
	c, _ := testCache(0, time.Minute)
	f := &fakeGens{gen: 1}
	p := principal{id: uuid.New(), gen: 1}
	ctx := context.Background()
	_ = checkGeneration(ctx, c, f.lookup, p, true)
	f.err = account.ErrUserGone
	if err := checkGeneration(ctx, c, f.lookup, p, true); !errors.Is(err, errTokenInvalid) {
		t.Fatalf("消えた人は断る: %v", err)
	}
	f.err = errors.New("down")
	if err := checkGeneration(ctx, c, f.lookup, p, true); errors.Is(err, errTokenInvalid) || err == nil {
		t.Fatalf("消えた人の覚えは捨てる: %v", err)
	}
}

func TestBumpsGeneration(t *testing.T) {
	for _, c := range []struct {
		m, p string
		want bool
	}{
		{"POST", "/password-resets/confirm", true},
		{"POST", "/me/totp/confirm", true},
		{"POST", "/backchannel-logout", true},
		{"DELETE", "/me", true},
		{"GET", "/me", false},
		{"POST", "/posts", false},
	} {
		if got := bumpsGeneration(c.m, c.p); got != c.want {
			t.Errorf("%s %s: %v", c.m, c.p, got)
		}
	}
}

package mfa

import (
	"context"
	"encoding/base32"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

type plainBox struct{}

func (plainBox) Seal(p []byte) ([]byte, error) { return p, nil }
func (plainBox) Open(e []byte) ([]byte, error) { return e, nil }

// fakeStore は、表の偽物（day35 の core のテストと同じ作り）
type fakeStore struct {
	mu       sync.Mutex
	cred     map[uuid.UUID]*Cred
	recovery map[uuid.UUID]map[string]bool // ハッシュ → 使用済みか
}

func newStore() *fakeStore {
	return &fakeStore{cred: map[uuid.UUID]*Cred{}, recovery: map[uuid.UUID]map[string]bool{}}
}

func (f *fakeStore) Get(_ context.Context, id uuid.UUID) (Cred, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.cred[id]
	if !ok {
		return Cred{}, false, nil
	}
	return *c, true, nil
}
func (f *fakeStore) SavePending(_ context.Context, id uuid.UUID, enc []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.cred[id]; c != nil && c.Confirmed {
		return ErrAlreadyEnabled
	}
	f.cred[id] = &Cred{Secret: enc}
	return nil
}
func (f *fakeStore) Confirm(_ context.Context, id uuid.UUID, step int64, rec [][]byte, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cred[id].Confirmed, f.cred[id].LastStep = true, step
	f.recovery[id] = map[string]bool{}
	for _, h := range rec {
		f.recovery[id][string(h)] = false
	}
	return nil
}
func (f *fakeStore) Advance(_ context.Context, id uuid.UUID, step int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cred[id].LastStep >= step {
		return false, nil
	}
	f.cred[id].LastStep = step
	return true, nil
}
func (f *fakeStore) UseRecovery(_ context.Context, id uuid.UUID, h []byte, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	used, ok := f.recovery[id][string(h)]
	if !ok || used {
		return false, nil
	}
	f.recovery[id][string(h)] = true
	return true, nil
}
func (f *fakeStore) RecoveryLeft(_ context.Context, id uuid.UUID) (int, error) {
	n := 0
	for _, used := range f.recovery[id] {
		if !used {
			n++
		}
	}
	return n, nil
}
func (f *fakeStore) Delete(_ context.Context, id uuid.UUID) error {
	delete(f.cred, id)
	delete(f.recovery, id)
	return nil
}

func setup(t *testing.T) (*Service, *clock, uuid.UUID, []byte) {
	t.Helper()
	ck := &clock{time.Unix(1_700_000_010, 0)}
	s := &Service{Store: newStore(), Box: plainBox{}, Clock: ck, Issuer: "SNS", Skew: 1}
	id := uuid.New()
	su, err := s.Begin(context.Background(), id, "alice")
	if err != nil {
		t.Fatal(err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(su.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return s, ck, id, secret
}

func code(secret []byte, at time.Time) string { return totp(secret, at.Unix()/period) }

func TestEnableAndLogin(t *testing.T) {
	ctx := context.Background()
	s, ck, id, secret := setup(t)
	if on, _ := s.Enabled(ctx, id); on {
		t.Fatal("確認前は有効ではない")
	}
	if _, err := s.Confirm(ctx, id, "000000"); err != ErrBadCode {
		t.Fatalf("違うコードは断る: %v", err)
	}
	codes, err := s.Confirm(ctx, id, code(secret, ck.t))
	if err != nil || len(codes) != RecoveryCount {
		t.Fatalf("有効にして回復コードが %d 個: %v %d", RecoveryCount, err, len(codes))
	}
	if on, _ := s.Enabled(ctx, id); !on {
		t.Fatal("有効になる")
	}
	// 確認に使った窓のコードは、ログインでは使えない（使い回しを断る）
	if ok, _ := s.Check(ctx, id, code(secret, ck.t)); ok {
		t.Fatal("確認に使ったコードを、ログインで通した")
	}
	ck.t = ck.t.Add(30 * time.Second)
	c := code(secret, ck.t)
	if ok, _ := s.Check(ctx, id, c); !ok {
		t.Fatal("次の窓のコードは通る")
	}
	if ok, _ := s.Check(ctx, id, c); ok {
		t.Fatal("同じコードは 2 回通らない")
	}
}

func TestSkew(t *testing.T) {
	ctx := context.Background()
	s, ck, id, secret := setup(t)
	if _, err := s.Confirm(ctx, id, code(secret, ck.t)); err != nil {
		t.Fatal(err)
	}
	// 端末の時計が 1 窓進んでいる・遅れている分は通し、2 窓は断る
	ck.t = ck.t.Add(60 * time.Second)
	if ok, _ := s.Check(ctx, id, code(secret, ck.t.Add(-60*time.Second+30*time.Second))); !ok { // 1 窓前
		t.Fatal("1 窓前は通る")
	}
	if ok, _ := s.Check(ctx, id, code(secret, ck.t.Add(120*time.Second))); ok { // 2 窓先
		t.Fatal("2 窓先は断る")
	}
}

func TestRecovery(t *testing.T) {
	ctx := context.Background()
	s, ck, id, secret := setup(t)
	codes, _ := s.Confirm(ctx, id, code(secret, ck.t))
	if ok, _ := s.Check(ctx, id, strings.ToUpper(codes[0])); !ok {
		t.Fatal("回復コードは大文字でも通る")
	}
	if ok, _ := s.Check(ctx, id, codes[0]); ok {
		t.Fatal("回復コードは 1 回きり")
	}
	if n, _ := s.Left(ctx, id); n != RecoveryCount-1 {
		t.Fatalf("残り %d", n)
	}
	if ok, _ := s.Check(ctx, id, "aaaaa-aaaaa"); ok {
		t.Fatal("違う回復コードは断る")
	}
}

func TestBeginTwiceAndDisable(t *testing.T) {
	ctx := context.Background()
	s, ck, id, secret := setup(t)
	s.Confirm(ctx, id, code(secret, ck.t))
	if _, err := s.Begin(ctx, id, "alice"); err != ErrAlreadyEnabled {
		t.Fatalf("有効なら秘密を作り直させない: %v", err)
	}
	s.Disable(ctx, id)
	if on, _ := s.Enabled(ctx, id); on {
		t.Fatal("消せる")
	}
}

func TestURL(t *testing.T) {
	s, _, id, _ := setup(t)
	su, _ := s.Begin(context.Background(), id, "a b")
	if !strings.HasPrefix(su.URL, "otpauth://totp/SNS:a%20b?") || !strings.Contains(su.URL, "secret="+su.Secret) {
		t.Fatal(su.URL)
	}
}

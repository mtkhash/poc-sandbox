package datakey

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// memStore は、keys の表の偽物（day60 ステップ3）
type memStore struct {
	mu    sync.Mutex
	m     map[uuid.UUID][]byte
	loads int
	first uuid.UUID
}

func (s *memStore) Insert(_ context.Context, id uuid.UUID, enc []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[id]; !ok {
		if len(s.m) == 0 {
			s.first = id
		}
		s.m[id] = enc
	}
	return nil
}

func (s *memStore) Load(_ context.Context, ids []uuid.UUID) (map[uuid.UUID][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loads++
	out := map[uuid.UUID][]byte{}
	for _, id := range ids {
		if v, ok := s.m[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func (s *memStore) Delete(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
	return nil
}

func (s *memStore) Oldest(context.Context) (uuid.UUID, []byte, error) {
	return s.first, s.m[s.first], nil
}

// 復元で DATA_KEK を取り違えた時に、起動で気づく（day90 ステップ4）
func TestCheckFindsWrongKEK(t *testing.T) {
	ctx := context.Background()
	st := &memStore{m: map[uuid.UUID][]byte{}}
	right, _ := New(st, make([]byte, 32), 0)
	other := make([]byte, 32)
	other[0] = 1
	wrong, _ := New(st, other, 0)
	if err := wrong.Check(ctx); err != nil {
		t.Fatalf("鍵が1つもない時は、どの KEK でも通す: %v", err)
	}
	if err := right.Ensure(ctx, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := right.Check(ctx); err != nil {
		t.Fatalf("正しい KEK を断った: %v", err)
	}
	if err := wrong.Check(ctx); !errors.Is(err, ErrWrongKEK) {
		t.Fatalf("違う KEK を通した: %v", err)
	}
}

func TestSealOpenShred(t *testing.T) {
	ctx := context.Background()
	st := &memStore{m: map[uuid.UUID][]byte{}}
	kr, err := New(st, make([]byte, 32), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	a, b := uuid.New(), uuid.New()
	ct, err := kr.Seal(ctx, a, FieldBody, "こんにちは")
	if err != nil {
		t.Fatal(err)
	}
	set, _ := kr.Get(ctx, a, b)
	if v, ok := set.Open(a, FieldBody, ct); !ok || v != "こんにちは" {
		t.Fatalf("開けない: %q %v", v, ok)
	}
	if _, ok := set.Open(a, FieldBio, ct); ok {
		t.Fatal("別の列として開けてしまった")
	}
	if _, ok := set.Open(b, FieldBody, ct); ok {
		t.Fatal("別の人として開けてしまった")
	}
	// 覚えがあるので、もう一度引いても表は読まない
	before := st.loads
	_, _ = kr.Get(ctx, a)
	if st.loads != before {
		t.Fatalf("覚えを使わなかった: %d → %d", before, st.loads)
	}
	if err := kr.Shred(ctx, a); err != nil {
		t.Fatal(err)
	}
	set, _ = kr.Get(ctx, a)
	if _, ok := set.Open(a, FieldBody, ct); ok {
		t.Fatal("鍵を消した後に開けてしまった")
	}
	if got := set.Text(a, FieldBody, nil, ct, "gone"); got != "gone" {
		t.Fatalf("置き換えにならない: %q", got)
	}
}

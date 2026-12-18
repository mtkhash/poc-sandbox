package password

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"sns-api/internal/account/internal/core/account"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// store は、1人分のハッシュを持つ偽の DB（day57 ステップ5）
type store struct {
	id      uuid.UUID
	hash    string
	rehashN int
}

func (s *store) hasher() Hasher {
	return Hasher{
		ByName: func(_ context.Context, name string) (account.User, string, error) {
			if name != "alice" {
				return account.User{}, "", account.ErrNotFound
			}
			return account.User{ID: s.id, Name: name}, s.hash, nil
		},
		Rehash: func(_ context.Context, id uuid.UUID, old, new string) error {
			if id == s.id && s.hash == old {
				s.hash = new
				s.rehashN++
			}
			return nil
		},
	}
}

const pw = "correct horse battery staple"

func TestHashIsArgon2id(t *testing.T) {
	h, err := Hasher{}.Hash(pw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$", argonMemory, argonTime, argonThreads)) {
		t.Fatalf("hash = %s", h)
	}
	// 72 バイトを超えても作れる（bcrypt の上限はなくなった）
	if _, err := (Hasher{}).Hash(strings.Repeat("あ", 30)); err != nil {
		t.Fatal(err)
	}
}

func TestBcryptUserIsRehashed(t *testing.T) {
	old, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	s := &store{id: uuid.New(), hash: string(old)}
	if _, ok, err := s.hasher().Check(context.Background(), "alice", pw); err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if !strings.HasPrefix(s.hash, "$argon2id$") || s.rehashN != 1 {
		t.Fatalf("hash = %s, rehash = %d", s.hash, s.rehashN)
	}
	// 作り直した後も同じパスワードで通り、もう作り直さない
	if _, ok, _ := s.hasher().Check(context.Background(), "alice", pw); !ok || s.rehashN != 1 {
		t.Fatalf("ok=%v rehash=%d", ok, s.rehashN)
	}
}

func TestWrongPasswordDoesNotRehash(t *testing.T) {
	old, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	s := &store{id: uuid.New(), hash: string(old)}
	if _, ok, _ := s.hasher().Check(context.Background(), "alice", "wrong"); ok || s.rehashN != 0 {
		t.Fatalf("ok=%v rehash=%d", ok, s.rehashN)
	}
}

func TestStaleArgon2idIsRehashed(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte(pw), salt, 1, 8192, 1, 32)
	b64 := base64.RawStdEncoding
	old := fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=1$%s$%s", b64.EncodeToString(salt), b64.EncodeToString(key))
	s := &store{id: uuid.New(), hash: old}
	if _, ok, _ := s.hasher().Check(context.Background(), "alice", pw); !ok || s.rehashN != 1 {
		t.Fatalf("ok=%v rehash=%d", ok, s.rehashN)
	}
	if !strings.Contains(s.hash, fmt.Sprintf("m=%d,t=%d", argonMemory, argonTime)) {
		t.Fatalf("hash = %s", s.hash)
	}
}

func TestCurrentArgon2idIsKept(t *testing.T) {
	h, _ := Hasher{}.Hash(pw)
	s := &store{id: uuid.New(), hash: h}
	if _, ok, _ := s.hasher().Check(context.Background(), "alice", pw); !ok || s.rehashN != 0 || s.hash != h {
		t.Fatalf("ok=%v rehash=%d", ok, s.rehashN)
	}
}

func TestBrokenHashIsMismatch(t *testing.T) {
	for _, h := range []string{"$argon2id$v=19$m=x$a$b", "$argon2id$v=18$m=19456,t=2,p=1$YQ$YQ", "plain", "$argon2id$v=19$m=19456,t=2,p=1$!!$YQ"} {
		s := &store{id: uuid.New(), hash: h}
		if _, ok, err := s.hasher().Check(context.Background(), "alice", pw); ok || err != nil || s.rehashN != 0 {
			t.Fatalf("%s: ok=%v err=%v rehash=%d", h, ok, err, s.rehashN)
		}
	}
}

func TestUnknownNameIsMismatch(t *testing.T) {
	s := &store{id: uuid.New()}
	if _, ok, err := s.hasher().Check(context.Background(), "nobody", pw); ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

// NFC にそろえてから照らす（day31 ステップ3）。作り直したハッシュも NFC で作る
func TestNormalizedRehash(t *testing.T) {
	nfd := "がぎ-password-xyz" // 「が」を2つの符号で
	nfc := "がぎ-password-xyz"
	old, _ := bcrypt.GenerateFromPassword([]byte(nfc), bcrypt.MinCost)
	s := &store{id: uuid.New(), hash: string(old)}
	if _, ok, _ := s.hasher().Check(context.Background(), "alice", nfd); !ok || s.rehashN != 1 {
		t.Fatalf("ok=%v rehash=%d", ok, s.rehashN)
	}
	if _, ok, _ := s.hasher().Check(context.Background(), "alice", nfc); !ok {
		t.Fatal("NFC で通らない")
	}
}

// day57 ステップ6: 同時のハッシュの札。N=1 で1本が札を持っている間に、もう1本は待ちの上限で ErrBusy になる
func TestLimitBusyThenFree(t *testing.T) {
	h, _ := Hasher{}.Hash(pw)
	s := &store{id: uuid.New(), hash: h}
	b := s.hasher()
	b.Limit = NewLimit(1, 50*time.Millisecond)

	done, err := b.Limit.acquire(context.Background()) // 1本目が札を持っている
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, _, err := b.Check(context.Background(), "alice", pw); !errors.Is(err, account.ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	if d := time.Since(start); d < 50*time.Millisecond || d > time.Second {
		t.Fatalf("待った時間 = %v（上限 50ms の分だけ待つはず）", d)
	}
	if _, err := b.Hash(pw); !errors.Is(err, account.ErrBusy) { // 登録・リセットのハッシュも同じ札
		t.Fatalf("Hash err = %v, want ErrBusy", err)
	}
	// いない名前も、同じに 503（札の待ちで登録の有無が分からないように）
	if _, _, err := b.Check(context.Background(), "nobody", pw); !errors.Is(err, account.ErrBusy) {
		t.Fatalf("いない名前 err = %v, want ErrBusy", err)
	}

	done() // 札が返れば通る
	if _, ok, err := b.Check(context.Background(), "alice", pw); err != nil || !ok {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
	if len(b.Limit.slots) != 0 {
		t.Fatalf("札が返っていない: %d", len(b.Limit.slots))
	}
}

// ctx が先に切れたら、待ちの上限より前に ErrBusy
func TestLimitHonorsContext(t *testing.T) {
	l := NewLimit(1, time.Hour)
	done, _ := l.acquire(context.Background())
	defer done()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := l.acquire(ctx); !errors.Is(err, account.ErrBusy) {
		t.Fatalf("err = %v", err)
	}
}

// 作り直しは、札が空いていなければ飛ばす（ログインは通す）。照合の札は返した後なので、照合の分は通る
func TestRehashSkippedWhenBusy(t *testing.T) {
	old, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	s := &store{id: uuid.New(), hash: string(old)}
	b := s.hasher()
	b.Limit = NewLimit(1, time.Second)
	hold, _ := b.Limit.acquire(context.Background()) // ほかのログインが札を持っている
	if _, ok := b.Limit.tryAcquire(); ok {
		t.Fatal("埋まっているのに取れた")
	}
	b.rehash(context.Background(), s.id, s.hash, pw)
	if s.rehashN != 0 {
		t.Fatalf("埋まっているのに作り直した: %d", s.rehashN)
	}
	hold()
	if _, ok, err := b.Check(context.Background(), "alice", pw); err != nil || !ok {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
	if s.rehashN != 1 {
		t.Fatalf("空いている時は作り直す: %d", s.rehashN)
	}
}

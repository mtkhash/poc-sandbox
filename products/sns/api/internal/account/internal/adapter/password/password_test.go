package password

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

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

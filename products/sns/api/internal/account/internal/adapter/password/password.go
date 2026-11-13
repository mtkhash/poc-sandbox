// Package password は、パスワードのハッシュと照合（day23・day31 ステップ3）。day35 で adapter に移した。
// account.Passwords・reset.Passwords を満たす。
// day57 ステップ5: 新しく作るハッシュを bcrypt から argon2id に替えた。bcrypt の人は、照合が通った時に argon2id で作り直す
// （DB には平文がないので、まとめては作り直せない）。ハッシュの先頭（$2a$ か $argon2id$）で、どちらで照らすかを決める
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"sns-api/internal/account/internal/core/account"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/text/unicode/norm"
)

// argon2id の設定（day57 ステップ5。OWASP の m=19 MiB, t=2, p=1。day38 ステップ7 の測定で、この Mac で 1 回 25ms）。
// 設定はハッシュの文字列（PHC）の中に残るので、後で強くしても、古いハッシュは古い設定で照らせて、通った時に作り直せる
const (
	argonMemory  = 19456 // KiB
	argonTime    = 2
	argonThreads = 1
	argonSaltLen = 16
	argonKeyLen  = 32
)

// dummyHash は、いない名前でもハッシュを1回まわすためのもの（まわさないと、登録された名前が時間で分かる。day23 のステップ1）。
// day57 ステップ5: 今の設定の argon2id にそろえた（bcrypt のままだと、65ms と 25ms の差で「作り直し済みの人がいる名前」が分かる）
var dummyHash = mustHash("dummy-password-for-timing")

func mustHash(pw string) string {
	h, err := hashArgon2id(pw)
	if err != nil {
		panic(err)
	}
	return h
}

// normalize は、Unicode の NFC にそろえる（day31 ステップ3。NIST SP 800-63B-4）。
// 「が」を1文字（U+304C）で打つ端末と、「か」＋濁点（U+304B U+3099）で打つ端末があり、見た目が同じでもバイトが違うと別物として扱われる
func normalize(pw string) string { return norm.NFC.String(pw) }

// Hasher は、名前から利用者とハッシュを引く口（ByName）を使って、パスワードを確かめる。
// Rehash は、照合が通った人のハッシュを作り直す口（day57 ステップ5）。今のハッシュが old の時だけ new に替える（同時のログインやパスワードの変更と競合しても、後から来た古い値で上書きしない）。nil なら作り直さない
type Hasher struct {
	// ByName は、いなければ account.ErrNotFound。パスワードのない人（Google だけで登録）は hash が ""
	ByName func(ctx context.Context, name string) (u account.User, hash string, err error)
	Rehash func(ctx context.Context, id uuid.UUID, old, new string) error
}

// Hash は argon2id で作る。bcrypt と違い 72 バイトの上限はない（day31 の 64 文字の上限は API の検査に残す）
func (Hasher) Hash(pw string) (string, error) { return hashArgon2id(normalize(pw)) }

func hashArgon2id(pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// phc は、argon2id のハッシュの文字列を読んだもの
type phc struct {
	memory  uint32
	time    uint32
	threads uint8
	salt    []byte
	key     []byte
}

var errBadHash = errors.New("unrecognized password hash")

func parseArgon2id(h string) (phc, error) {
	// $argon2id$v=19$m=19456,t=2,p=1$塩$ハッシュ → ["", "argon2id", "v=19", "m=...", 塩, ハッシュ]
	parts := strings.Split(h, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return phc{}, errBadHash
	}
	var v int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return phc{}, errBadHash
	}
	var p phc
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil || p.memory == 0 || p.time == 0 || p.threads == 0 {
		return phc{}, errBadHash
	}
	var err error
	b64 := base64.RawStdEncoding
	if p.salt, err = b64.DecodeString(parts[4]); err != nil || len(p.salt) == 0 {
		return phc{}, errBadHash
	}
	if p.key, err = b64.DecodeString(parts[5]); err != nil || len(p.key) == 0 {
		return phc{}, errBadHash
	}
	return p, nil
}

func isBcrypt(h string) bool {
	return strings.HasPrefix(h, "$2a$") || strings.HasPrefix(h, "$2b$") || strings.HasPrefix(h, "$2y$")
}

// verify は、ハッシュの形で照らし方を選ぶ。stale は、合っていて今の設定で作り直すべき時（bcrypt・設定の違う argon2id）
func verify(h, pw string) (ok, stale bool, err error) {
	switch {
	case isBcrypt(h):
		return bcrypt.CompareHashAndPassword([]byte(h), []byte(pw)) == nil, true, nil
	case strings.HasPrefix(h, "$argon2id$"):
		p, err := parseArgon2id(h)
		if err != nil {
			return false, false, err
		}
		key := argon2.IDKey([]byte(pw), p.salt, p.time, p.memory, p.threads, uint32(len(p.key)))
		ok := subtle.ConstantTimeCompare(key, p.key) == 1
		stale = p.memory != argonMemory || p.time != argonTime || p.threads != argonThreads || len(p.key) != argonKeyLen
		return ok, stale, nil
	default:
		return false, false, errBadHash
	}
}

func (b Hasher) Check(ctx context.Context, name, pw string) (account.User, bool, error) {
	u, hash, err := b.ByName(ctx, name)
	if errors.Is(err, account.ErrNotFound) {
		_, _, _ = verify(dummyHash, pw)
		return account.User{}, false, nil
	}
	if err != nil {
		return account.User{}, false, err
	}
	if hash == "" { // Google だけで登録した人（day29）。パスワードがないので、いない名前と同じに扱う
		_, _, _ = verify(dummyHash, pw)
		return account.User{}, false, nil
	}
	pw = normalize(pw)
	ok, stale, err := verify(hash, pw)
	if err != nil { // 読めない形のハッシュ。合わないとして扱い、記録だけ残す
		slog.ErrorContext(ctx, "password hash unreadable", "user", u.ID, "err", err)
		return account.User{}, false, nil
	}
	if ok && stale && b.Rehash != nil {
		b.rehash(ctx, u.ID, hash, pw)
	}
	return u, ok, nil
}

// rehash は、照合が通った平文で今の設定のハッシュを作り直す。失敗してもログインは通す（次のログインでまた試す）
func (b Hasher) rehash(ctx context.Context, id uuid.UUID, old, pw string) {
	h, err := hashArgon2id(pw)
	if err == nil {
		err = b.Rehash(ctx, id, old, h)
	}
	if err != nil {
		slog.WarnContext(ctx, "password rehash failed", "user", id, "err", err)
	}
}

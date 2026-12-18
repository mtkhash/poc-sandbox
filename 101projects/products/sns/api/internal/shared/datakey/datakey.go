// Package datakey は、利用者ごとのデータの鍵（DEK）で、その人の文章（投稿の本文・表示名・自己紹介）を暗号化する（day60 ステップ3。暗号シュレッディング）。
// 退会の時は DEK を消すだけで、過去のバックアップに残る暗号文も、もう誰も開けない。
//
// 置き場所: DEK は sns の DB ではなく、別の DB（keys）に別のロールで置く。sns の dump に鍵が入ると、古い dump から鍵ごと戻せてしまう。
// DEK は、DB の外の鍵（KEK、環境変数 DATA_KEK）で包んで置く（keys の表だけが漏れても開けない。TOTP の秘密と同じ置き方）。
//
// shared に置くのは、account（登録の時の表示名）と social（投稿・プロフィール）の両方が、同じ人の同じ鍵を使うため。
// どちらのモジュールも import しない（archtest）。shared は core と同じく外のライブラリを import しないので、keys の DB の口（Store）は
// モジュールに属さない外の相手として internal/adapter/keystore に置く
package datakey

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

// Store は、keys の DB への口（実装は internal/adapter/keystore）。dek_enc は KEK で包んだ物
type Store interface {
	Insert(ctx context.Context, id uuid.UUID, dekEnc []byte) error // もうあれば何もしない
	Load(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]byte, error)
	Delete(ctx context.Context, id uuid.UUID) error
	Oldest(ctx context.Context) (id uuid.UUID, dekEnc []byte, err error) // いちばん古い1人。誰もいなければ dekEnc は nil
}

// ErrWrongKEK は、DATA_KEK が、今ある鍵を包んだ物と違う（Check）
var ErrWrongKEK = errors.New("DATA_KEK が、keys の DB にある鍵を包んだ値と違います")

// 暗号の列の名前。AAD に入れるので、別の列・別の人の暗号文と入れ替えても開けない。account と social が同じ名前を使う
const (
	FieldBody        = "posts.body"
	FieldDisplayName = "users.display_name"
	FieldBio         = "users.bio"
)

// Keyring は、keys の DB の DEK を引いて、メモリに TTL の間だけ覚える。nil なら暗号化しない（今までどおり平文の列に書く）
type Keyring struct {
	store Store
	kek   cipher.AEAD
	ttl   time.Duration // 0 なら覚えない

	mu    sync.Mutex
	cache map[uuid.UUID]entry

	// Lookups は、keys の DB を引いた回数（計測用）
	Lookups atomic.Int64
}

type entry struct {
	aead cipher.AEAD
	at   time.Time
}

func New(store Store, kek []byte, ttl time.Duration) (*Keyring, error) {
	a, err := gcm(kek)
	if err != nil {
		return nil, err
	}
	return &Keyring{store: store, kek: a, ttl: ttl, cache: map[uuid.UUID]entry{}}, nil
}

func gcm(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("鍵は32バイトにしてください")
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// Ensure は、その人の DEK を作る（もうあれば何もしない）。登録の時と、まだ鍵のない人が初めて暗号化して書く時
func (k *Keyring) Ensure(ctx context.Context, id uuid.UUID) error {
	dek := make([]byte, 32)
	if _, err := rand.Read(dek); err != nil {
		return err
	}
	return k.store.Insert(ctx, id, seal(k.kek, dek, id[:]))
}

// Check は、今の KEK で既にある鍵を開けるかを、起動の時に1人分だけ確かめる（day90 ステップ4）。
// 違う KEK のまま動くと、今いる人の投稿は読み書きとも 500 になる一方、新しい人の鍵は違う KEK で包まれ、
// 後から正しい KEK に戻しても、その人たちの分が開けなくなる。いちばん古い人で見るのは、混ざった後でも元の KEK と比べるため
func (k *Keyring) Check(ctx context.Context) error {
	id, enc, err := k.store.Oldest(ctx)
	if err != nil || enc == nil {
		return err
	}
	if _, err := open(k.kek, enc, id[:]); err != nil {
		return ErrWrongKEK
	}
	return nil
}

// Set は、何人かの DEK。持っていない人（退会して鍵を消した人）は入らない
type Set map[uuid.UUID]cipher.AEAD

// Get は、ids の人の DEK をまとめて引く（覚えにない人だけ、1回の問い合わせで）
func (k *Keyring) Get(ctx context.Context, ids ...uuid.UUID) (Set, error) {
	out := Set{}
	if k == nil {
		return out, nil
	}
	var miss []uuid.UUID
	now := time.Now()
	k.mu.Lock()
	for _, id := range ids {
		if _, dup := out[id]; dup {
			continue
		}
		if e, ok := k.cache[id]; ok && k.ttl > 0 && now.Sub(e.at) < k.ttl {
			out[id] = e.aead
			continue
		}
		miss = append(miss, id)
	}
	k.mu.Unlock()
	if len(miss) == 0 {
		return out, nil
	}
	k.Lookups.Add(1)
	encs, err := k.store.Load(ctx, miss)
	if err != nil {
		return nil, err
	}
	for id, enc := range encs {
		dek, err := open(k.kek, enc, id[:])
		if err != nil {
			return nil, err
		}
		a, err := gcm(dek)
		if err != nil {
			return nil, err
		}
		out[id] = a
		if k.ttl > 0 {
			k.mu.Lock()
			k.cache[id] = entry{aead: a, at: now}
			k.mu.Unlock()
		}
	}
	return out, nil
}

// Seal は、id の人の DEK で plain を暗号化する。鍵がまだなければ作る。field は列の名前（別の列・別の人の暗号文と入れ替えられないよう、AAD に入れる）
func (k *Keyring) Seal(ctx context.Context, id uuid.UUID, field, plain string) ([]byte, error) {
	s, err := k.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if s[id] == nil {
		if err := k.Ensure(ctx, id); err != nil {
			return nil, err
		}
		k.Forget(id)
		if s, err = k.Get(ctx, id); err != nil {
			return nil, err
		}
	}
	return seal(s[id], []byte(plain), aad(id, field)), nil
}

// Open は、id の人の暗号文を開く。鍵がない（消された）・合わない時は ok = false
func (s Set) Open(id uuid.UUID, field string, ct []byte) (string, bool) {
	a := s[id]
	if a == nil {
		return "", false
	}
	p, err := open(a, ct, aad(id, field))
	return string(p), err == nil
}

// Shred は、その人の DEK を消す（退会）。この台の覚えも消す。ほかの台の覚えは、TTL（DATA_KEY_CACHE）が切れるまで残る
func (k *Keyring) Shred(ctx context.Context, id uuid.UUID) error {
	err := k.store.Delete(ctx, id)
	k.Forget(id)
	return err
}

func (k *Keyring) Forget(id uuid.UUID) {
	k.mu.Lock()
	delete(k.cache, id)
	k.mu.Unlock()
}

func aad(id uuid.UUID, field string) []byte { return append(id[:len(id):len(id)], field...) }

// seal は、nonce（12バイト）‖ 暗号文
func seal(a cipher.AEAD, plain, aad []byte) []byte {
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return a.Seal(nonce, nonce, plain, aad)
}

func open(a cipher.AEAD, ct, aad []byte) ([]byte, error) {
	if len(ct) < a.NonceSize() {
		return nil, errors.New("暗号文が短すぎます")
	}
	return a.Open(nil, ct[:a.NonceSize()], ct[a.NonceSize():], aad)
}

// Text は、平文の列と暗号の列の組から、見せる値を決める。暗号の列があれば開き、開けなければ gone を返す。
// 暗号化の前に書いた行（平文の列だけ）は、そのまま（expand の間は混ざる）
func (s Set) Text(id uuid.UUID, field string, plain *string, enc []byte, gone string) string {
	if enc != nil {
		if v, ok := s.Open(id, field, enc); ok {
			return v
		}
		return gone
	}
	if plain != nil {
		return *plain
	}
	return gone
}

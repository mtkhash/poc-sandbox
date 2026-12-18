// Package mfa は、2 段階認証（day38）。いまは TOTP（RFC 6238）と回復コード。
// 決まりはここ: 秘密は暗号化して持つ、確かめた窓より前のコードは使えない（同じコードの使い回しを断る）、
// 回復コードは 1 回きり・ハッシュで持つ、有効にするには画面に出した秘密でコードを 1 回通す。
// 秘密の暗号化（Box）と表（Store）は adapter
package mfa

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrAlreadyEnabled = errors.New("already enabled")
	ErrNoSetup        = errors.New("no pending setup")
	ErrBadCode        = errors.New("bad code")
	ErrWrongPassword  = errors.New("wrong password")
	ErrNoPassword     = errors.New("account has no password") // Google だけで登録した人。再確認に使えるものがない
)

// TooManyError は、試行が多すぎること。Wait 待てば、また試せる
type TooManyError struct{ Wait time.Duration }

func (e *TooManyError) Error() string { return "too many attempts, wait " + e.Wait.String() }

// User は、設定を変える人（ログインしている人）
type User struct {
	ID   uuid.UUID
	Name string
}

// Passwords は、もう一度本人を確かめる口（盗まれたセッションだけでは、2 段目を登録も外しもできない）
type Passwords interface {
	Check(ctx context.Context, name, password string) (bool, error)
}

// Limiter は、試行を数える口。0 なら試してよい。キーは「totp:名前」で、ログインとは別のバケツ
type Limiter interface {
	Allow(ctx context.Context, key, ip string) (time.Duration, error)
}

// RecoveryCount は、有効にした時に渡す回復コードの数
const RecoveryCount = 10

type Cred struct {
	Secret    []byte // 暗号化したまま
	Confirmed bool
	LastStep  int64 // 最後に通したコードの窓（これ以下は使えない）
}

type Store interface {
	Get(ctx context.Context, id uuid.UUID) (Cred, bool, error)
	SavePending(ctx context.Context, id uuid.UUID, enc []byte) error // 確認前のものは置き換える。確認済みなら置き換えない（ErrAlreadyEnabled）
	// Confirm は、有効にし、回復コードを置き替え、その人のほかのログイン（JWT の世代・リフレッシュトークン）を止める。1つのトランザクションで（day60 ステップ6）
	Confirm(ctx context.Context, id uuid.UUID, step int64, recovery [][]byte, now time.Time) error
	Advance(ctx context.Context, id uuid.UUID, step int64) (bool, error)                     // last_step < step の時だけ進める。進めたら true
	UseRecovery(ctx context.Context, id uuid.UUID, hash []byte, now time.Time) (bool, error) // 使っていない 1 つを使用済みにする。あれば true
	RecoveryLeft(ctx context.Context, id uuid.UUID) (int, error)
	Delete(ctx context.Context, id uuid.UUID) error // 秘密と回復コードをすべて消す
}

// Box は、秘密を暗号化して持つ口（K は一方向にできない。サーバーが読めないと確かめられない）
type Box interface {
	Seal(plain []byte) ([]byte, error)
	Open(enc []byte) ([]byte, error)
}

type Clock interface{ Now() time.Time }

type Service struct {
	Store     Store
	Box       Box
	Clock     Clock
	Issuer    string
	Skew      int64
	Passwords Passwords
	Limiter   Limiter // 前後に許す窓の数。1 なら ±30 秒（時計のずれ）
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// Setup は、画面に 1 度だけ出す秘密と、QR コードにする otpauth の URL
type Setup struct{ Secret, URL string }

func (s *Service) Enabled(ctx context.Context, id uuid.UUID) (bool, error) {
	c, ok, err := s.Store.Get(ctx, id)
	return ok && c.Confirmed, err
}

// Left は、残りの回復コードの数
func (s *Service) Left(ctx context.Context, id uuid.UUID) (int, error) {
	return s.Store.RecoveryLeft(ctx, id)
}

// Begin は、新しい秘密を作って、確認前のものとして持つ。確認済みなら ErrAlreadyEnabled
func (s *Service) Begin(ctx context.Context, id uuid.UUID, name string) (Setup, error) {
	if on, err := s.Enabled(ctx, id); err != nil {
		return Setup{}, err
	} else if on {
		return Setup{}, ErrAlreadyEnabled
	}
	raw := make([]byte, 20) // HMAC-SHA1 の出力と同じ 160 ビット（RFC 4226）
	if _, err := rand.Read(raw); err != nil {
		return Setup{}, err
	}
	enc, err := s.Box.Seal(raw)
	if err != nil {
		return Setup{}, err
	}
	if err := s.Store.SavePending(ctx, id, enc); err != nil {
		return Setup{}, err
	}
	secret := b32.EncodeToString(raw)
	q := url.Values{"secret": {secret}, "issuer": {s.Issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return Setup{Secret: secret, URL: "otpauth://totp/" + url.PathEscape(s.Issuer+":"+name) + "?" + q.Encode()}, nil
}

// Confirm は、画面に出した秘密で作ったコードを 1 回通して、有効にする。回復コードをここで 1 度だけ渡す。
// 有効にした時、ほかの端末のログインは止める（day60 ステップ6）。有効にする前に盗まれていたリフレッシュトークンが、2段目を足しても生き続けたため
func (s *Service) Confirm(ctx context.Context, id uuid.UUID, code string) ([]string, error) {
	c, ok, err := s.Store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNoSetup
	}
	if c.Confirmed {
		return nil, ErrAlreadyEnabled
	}
	step, ok, err := s.match(c, code)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrBadCode
	}
	codes, hashes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := s.Store.Confirm(ctx, id, step, hashes, s.Clock.Now()); err != nil {
		return nil, err
	}
	return codes, nil
}

// Check は、ログインの 2 段目。6 桁ならコード、それ以外は回復コードとして確かめる。
// コードは、通した窓より後のものだけ通る（盗み見られた直後でも、同じコードは 2 回使えない）
func (s *Service) Check(ctx context.Context, id uuid.UUID, code string) (bool, error) {
	code = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code))
	if isDigits(code) {
		c, ok, err := s.Store.Get(ctx, id)
		if err != nil || !ok || !c.Confirmed {
			return false, err
		}
		step, ok, err := s.match(c, code)
		if err != nil || !ok {
			return false, err
		}
		return s.Store.Advance(ctx, id, step)
	}
	return s.Store.UseRecovery(ctx, id, hashRecovery(code), s.Clock.Now())
}

// Disable は、秘密と回復コードを消す
func (s *Service) Disable(ctx context.Context, id uuid.UUID) error { return s.Store.Delete(ctx, id) }

// match は、いまの窓の前後 Skew の中で、コードが合う窓を返す。LastStep 以下の窓は合わせない
func (s *Service) match(c Cred, code string) (int64, bool, error) {
	if len(code) != digits || !isDigits(code) {
		return 0, false, nil
	}
	secret, err := s.Box.Open(c.Secret)
	if err != nil {
		return 0, false, err
	}
	now := s.Clock.Now().Unix() / period
	for st := now - s.Skew; st <= now+s.Skew; st++ {
		if st > c.LastStep && subtle.ConstantTimeCompare([]byte(totp(secret, st)), []byte(code)) == 1 {
			return st, true, nil
		}
	}
	return 0, false, nil
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// 回復コードは 10 文字（50 ビット）。短いが 1 回きりで、確かめる回数は上限で止める。ハッシュは速い SHA-256 でよい
// （パスワードと違い、人が決めない一様な乱数なので、総当たりで絞れない）
func newRecoveryCodes() (codes []string, hashes [][]byte, err error) {
	enc := base32.StdEncoding.WithPadding(base32.NoPadding)
	for range RecoveryCount {
		raw := make([]byte, 7)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, err
		}
		c := strings.ToLower(enc.EncodeToString(raw)[:10])
		codes = append(codes, c[:5]+"-"+c[5:])
		hashes = append(hashes, hashRecovery(c))
	}
	return codes, hashes, nil
}

func hashRecovery(code string) []byte {
	h := sha256.Sum256([]byte(strings.ToLower(code)))
	return h[:]
}

// allow は、設定を変える操作の回数を数える。パスワードの確かめも、コードの確かめも、同じバケツで数える
func (s *Service) allow(ctx context.Context, who User, ip string) error {
	wait, err := s.Limiter.Allow(ctx, "totp:"+who.Name, ip)
	if err != nil {
		return err
	}
	if wait > 0 {
		return &TooManyError{Wait: wait}
	}
	return nil
}

func (s *Service) reauth(ctx context.Context, who User, password, ip string) error {
	if err := s.allow(ctx, who, ip); err != nil {
		return err
	}
	ok, err := s.Passwords.Check(ctx, who.Name, password)
	if err != nil {
		return err
	}
	if !ok {
		return ErrWrongPassword
	}
	return nil
}

// Start は、パスワードで確かめてから、新しい秘密を作る
func (s *Service) Start(ctx context.Context, who User, password, ip string) (Setup, error) {
	if err := s.reauth(ctx, who, password, ip); err != nil {
		return Setup{}, err
	}
	return s.Begin(ctx, who.ID, who.Name)
}

// Enable は、コードを回数を数えて確かめ、有効にする
func (s *Service) Enable(ctx context.Context, who User, code, ip string) ([]string, error) {
	if err := s.allow(ctx, who, ip); err != nil {
		return nil, err
	}
	return s.Confirm(ctx, who.ID, code)
}

// Remove は、パスワードと、いまのコード（回復コードでもよい）の両方で確かめてから、外す
func (s *Service) Remove(ctx context.Context, who User, password, code, ip string) error {
	if err := s.reauth(ctx, who, password, ip); err != nil {
		return err
	}
	ok, err := s.Check(ctx, who.ID, code)
	if err != nil {
		return err
	}
	if !ok {
		return ErrBadCode
	}
	return s.Disable(ctx, who.ID)
}

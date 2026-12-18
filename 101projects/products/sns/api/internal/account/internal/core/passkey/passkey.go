// Package passkey は、パスキー（WebAuthn。day38 ステップ5）。
// サーバーは公開鍵だけを持つ。決まりはここ: 登録の前にパスワードで再確認、チャレンジは 1 回きり・5 分、
// 署名の回数が増えていなければ（複製の疑い）断る、1 人 10 個まで。署名やその形の確かめは Ceremony（adapter。go-webauthn）に任せ、
// ここでは資格情報を中身の分からない JSON として扱う
package passkey

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

var (
	ErrWrongPassword = errors.New("wrong password")
	ErrNoPassword    = errors.New("account has no password")
	ErrChallenge     = errors.New("challenge invalid") // 知らない・期限切れ・使用済み・別の人のもの
	ErrFailed        = errors.New("assertion failed")  // 署名・オリジン・チャレンジなどが合わない
	ErrCloned        = errors.New("signature counter did not increase")
	ErrLimit         = errors.New("too many passkeys")
	ErrNotFound      = errors.New("passkey not found")
)

const (
	ChallengeTTL = 5 * time.Minute
	MaxPerUser   = 10
)

// TooManyError は、試行が多すぎること
type TooManyError struct{ Wait time.Duration }

func (e *TooManyError) Error() string { return "too many attempts, wait " + e.Wait.String() }

type User struct {
	ID   uuid.UUID
	Name string
}

type Passkey struct {
	ID         []byte
	Name       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	Blob       []byte // 資格情報（公開鍵・署名の回数など）。中身は Ceremony だけが読む
}

// ID は、API で見せる資格情報の ID（base64url）
func EncodeID(id []byte) string { return base64.RawURLEncoding.EncodeToString(id) }

type Store interface {
	SaveChallenge(ctx context.Context, id uuid.UUID, kind string, userID *uuid.UUID, session []byte, expires, now time.Time) error       // 期限切れの分も消す
	TakeChallenge(ctx context.Context, id uuid.UUID, kind string, now time.Time) (userID *uuid.UUID, session []byte, ok bool, err error) // 取ると消える
	Add(ctx context.Context, p Passkey, userID uuid.UUID, now time.Time) error
	List(ctx context.Context, userID uuid.UUID) ([]Passkey, error)
	ByCredential(ctx context.Context, credID []byte) (User, Passkey, bool, error)
	Update(ctx context.Context, credID, blob []byte, now time.Time) error
	Delete(ctx context.Context, userID uuid.UUID, credID []byte) (bool, error)
}

// Ceremony は、WebAuthn の儀式（チャレンジを作る・署名を確かめる）。実装は adapter/webauthn
type Ceremony interface {
	BeginRegistration(u User, existing [][]byte) (options, session []byte, err error)
	FinishRegistration(u User, session, response []byte) (credID, blob []byte, err error)
	BeginLogin() (options, session []byte, err error)
	// FinishLogin は、署名を確かめる。lookup は、署名に入っている資格情報の ID から、持ち主と保存した資格情報を引く
	FinishLogin(session, response []byte, lookup func(credID []byte) (User, []byte, error)) (Result, error)
}

// Result は、ログインの署名を確かめた結果。Blob は署名の回数などを更新した資格情報
type Result struct {
	User   User
	CredID []byte
	Blob   []byte
	Cloned bool
}

type Passwords interface {
	Check(ctx context.Context, name, password string) (bool, error)
}

type Limiter interface {
	Allow(ctx context.Context, key, ip string) (time.Duration, error)
}

// Sessions は、署名を確かめた人にトークンを渡す口（実装は account）
type Sessions interface {
	Open(ctx context.Context, u User) (Tokens, error)
}

type Tokens struct {
	Access, Refresh string
	Device          *string
	ExpiresIn       int
}

type Clock interface{ Now() time.Time }

type Service struct {
	Store     Store
	Ceremony  Ceremony
	Passwords Passwords
	Limiter   Limiter
	Sessions  Sessions
	Clock     Clock
}

func (s *Service) allow(ctx context.Context, key, ip string) error {
	wait, err := s.Limiter.Allow(ctx, key, ip)
	if err != nil {
		return err
	}
	if wait > 0 {
		return &TooManyError{Wait: wait}
	}
	return nil
}

func (s *Service) reauth(ctx context.Context, who User, password, ip string) error {
	if err := s.allow(ctx, "passkey:"+who.Name, ip); err != nil {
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

func (s *Service) List(ctx context.Context, id uuid.UUID) ([]Passkey, error) {
	return s.Store.List(ctx, id)
}

// Begin は、パスワードで確かめてから、登録のチャレンジを作る。すでに持っている資格情報は除く（同じ端末に 2 つ作らせない）
func (s *Service) Begin(ctx context.Context, who User, password, ip string) (uuid.UUID, []byte, error) {
	if err := s.reauth(ctx, who, password, ip); err != nil {
		return uuid.Nil, nil, err
	}
	have, err := s.Store.List(ctx, who.ID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	if len(have) >= MaxPerUser {
		return uuid.Nil, nil, ErrLimit
	}
	blobs := make([][]byte, len(have))
	for i, p := range have {
		blobs[i] = p.Blob
	}
	opts, session, err := s.Ceremony.BeginRegistration(who, blobs)
	if err != nil {
		return uuid.Nil, nil, err
	}
	return s.save(ctx, "register", &who.ID, opts, session)
}

func (s *Service) save(ctx context.Context, kind string, user *uuid.UUID, opts, session []byte) (uuid.UUID, []byte, error) {
	id := uuid.New()
	now := s.Clock.Now()
	if err := s.Store.SaveChallenge(ctx, id, kind, user, session, now.Add(ChallengeTTL), now); err != nil {
		return uuid.Nil, nil, err
	}
	return id, opts, nil
}

// Finish は、端末が作った資格情報を確かめて預かる。チャレンジは登録を始めた本人のものだけ
func (s *Service) Finish(ctx context.Context, who User, challenge uuid.UUID, response []byte, name string) (Passkey, error) {
	owner, session, ok, err := s.Store.TakeChallenge(ctx, challenge, "register", s.Clock.Now())
	if err != nil {
		return Passkey{}, err
	}
	if !ok || owner == nil || *owner != who.ID {
		return Passkey{}, ErrChallenge
	}
	credID, blob, err := s.Ceremony.FinishRegistration(who, session, response)
	if err != nil {
		slog.WarnContext(ctx, "passkey registration failed", "user", who.Name, "err", err)
		return Passkey{}, ErrFailed
	}
	p := Passkey{ID: credID, Name: name, Blob: blob}
	now := s.Clock.Now()
	if err := s.Store.Add(ctx, p, who.ID, now); err != nil {
		return Passkey{}, err
	}
	p.CreatedAt = now
	return p, nil
}

// Remove は、パスワードで確かめてから消す
func (s *Service) Remove(ctx context.Context, who User, credID []byte, password, ip string) error {
	if err := s.reauth(ctx, who, password, ip); err != nil {
		return err
	}
	ok, err := s.Store.Delete(ctx, who.ID, credID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// LoginBegin は、ユーザー名を聞かないログイン（端末の資格情報から選ばせる）のチャレンジを作る
func (s *Service) LoginBegin(ctx context.Context, ip string) (uuid.UUID, []byte, error) {
	if err := s.allow(ctx, "passkey-login", ip); err != nil {
		return uuid.Nil, nil, err
	}
	opts, session, err := s.Ceremony.BeginLogin()
	if err != nil {
		return uuid.Nil, nil, err
	}
	return s.save(ctx, "login", nil, opts, session)
}

// LoginFinish は、署名を確かめてトークンを渡す。署名の回数が増えていなければ、複製された鍵の疑いで断る
func (s *Service) LoginFinish(ctx context.Context, challenge uuid.UUID, response []byte, ip string) (Tokens, error) {
	if err := s.allow(ctx, "passkey-login", ip); err != nil {
		return Tokens{}, err
	}
	_, session, ok, err := s.Store.TakeChallenge(ctx, challenge, "login", s.Clock.Now())
	if err != nil {
		return Tokens{}, err
	}
	if !ok {
		return Tokens{}, ErrChallenge
	}
	res, err := s.Ceremony.FinishLogin(session, response, func(credID []byte) (User, []byte, error) {
		u, p, ok, err := s.Store.ByCredential(ctx, credID)
		if err != nil {
			return User{}, nil, err
		}
		if !ok {
			return User{}, nil, ErrNotFound
		}
		return u, p.Blob, nil
	})
	if err != nil {
		slog.WarnContext(ctx, "passkey login failed", "err", err)
		return Tokens{}, ErrFailed
	}
	if res.Cloned {
		slog.WarnContext(ctx, "passkey signature counter did not increase", "user", res.User.Name)
		return Tokens{}, ErrCloned
	}
	if err := s.Store.Update(ctx, res.CredID, res.Blob, s.Clock.Now()); err != nil {
		return Tokens{}, err
	}
	return s.Sessions.Open(ctx, res.User)
}

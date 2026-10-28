// Package identity は、外の IdP（Google）のアカウントとのひも付けと、それでのログイン・登録（day29）。day35 で core に移した。
// 確かめるのは BFF ではなく Go（IdP が署名していない ID トークンでは、BFF が乗っ取られてもログインできない）。
// ひも付けは sub で引く。メールでは引かない（メールが同じでも、別の人の口座かもしれない）
package identity

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

const Google = "google"

var (
	ErrDisabled      = errors.New("idp not configured") // Google でのログインが設定されていない
	ErrUnavailable   = errors.New("idp unavailable")    // 公開鍵を取得できない
	ErrInvalid       = errors.New("id token invalid")   // ID トークンを確かめられない
	ErrNotFound      = errors.New("not found")          // その Google のアカウントは、まだ登録されていない
	ErrNameTaken     = errors.New("name taken")
	ErrIdentityTaken = errors.New("identity taken")       // その Google のアカウントは、もう別の人にひも付いている
	ErrHasIdentity   = errors.New("already has identity") // 自分にはもう別の Google のアカウントがひも付いている
	ErrLastLogin     = errors.New("last login method")    // 外すとログインの手段がなくなる
)

// MFARequiredError は、Google で確かめられたが、2 段階認証を有効にした人なのでコードが要ること（day38 ステップ6）。
// Ticket は、パスワードの後に渡すものと同じ切符で、コードと一緒に POST /tokens/mfa に渡す
type MFARequiredError struct {
	Ticket    string
	ExpiresIn int
}

func (e *MFARequiredError) Error() string { return "second factor required" }

type Claims struct {
	Subject, Email string
	EmailVerified  bool
}

type User struct {
	ID   uuid.UUID
	Name string
}

type Identity struct {
	Provider  string
	Email     *string
	CreatedAt time.Time
}

type Identities struct {
	HasPassword bool
	Items       []Identity
}

// Tokens は、ログインしてできたアクセストークンとリフレッシュトークン
type Tokens struct {
	Access, Refresh string
	ExpiresIn       int
}

// IdP は、ID トークンを確かめる口。確かめられなければ ErrInvalid、公開鍵を取れなければ ErrUnavailable を包んで返す。実装は adapter/google
type IdP interface {
	Verify(ctx context.Context, idToken, nonce string) (Claims, error)
}

// Users は、表に対する口。実装は adapter/pg
type Users interface {
	ByIdentity(ctx context.Context, provider, subject string) (User, error) // いなければ ErrNotFound
	// Link は、ひも付けを入れる。同じ (provider, subject) がもうあれば入れず、その持ち主を返す。自分にもう別のひも付けがあれば ErrHasIdentity
	Link(ctx context.Context, userID uuid.UUID, provider, subject, email string, emailVerified bool) (owner uuid.UUID, err error)
	List(ctx context.Context, userID uuid.UUID) (Identities, error)
	Atomically(ctx context.Context, f func(Tx) error) error
}

type Tx interface {
	CreateUser(name, displayName string) (User, error)                                       // パスワードなしの利用者。名前が使われていれば ErrNameTaken
	AddIdentity(userID uuid.UUID, provider, subject, email string, emailVerified bool) error // 使われていれば ErrIdentityTaken
	LockUser(userID uuid.UUID) error                                                         // その人のひも付けを同時に外す2つの操作が、互いを見えないまま両方通らないように
	HasPassword(userID uuid.UUID) (bool, error)
	CountIdentities(userID uuid.UUID, exceptProvider string) (int, error)
	Linked(userID uuid.UUID, provider string) (bool, error)
	DeleteIdentity(userID uuid.UUID, provider string) error
}

// Sessions は、利用者にログインの鎖を作る口（名前とパスワード・Google で同じ）。実装は core/account
type Sessions interface {
	Login(ctx context.Context, u User) (Tokens, error)
}

type Service struct {
	IdP      IdP // nil なら ErrDisabled
	Users    Users
	Sessions Sessions
}

// verify は、ID トークンを確かめる。何が違ったかはログにだけ残す（外に詳しく返すと、偽造の手がかりになる）
func (s *Service) verify(ctx context.Context, idToken, nonce string) (Claims, error) {
	if s.IdP == nil {
		return Claims{}, ErrDisabled
	}
	c, err := s.IdP.Verify(ctx, idToken, nonce)
	switch {
	case errors.Is(err, ErrUnavailable):
		slog.WarnContext(ctx, "google", "err", err)
		return Claims{}, ErrUnavailable
	case err != nil:
		slog.InfoContext(ctx, "google id token rejected", "err", err)
		return Claims{}, ErrInvalid
	}
	return c, nil
}

// Login は、Google の ID トークンでログインする。ひも付いた利用者がいなければ ErrNotFound（BFF が名前を選ぶ画面へ送る）
func (s *Service) Login(ctx context.Context, idToken, nonce string) (Tokens, error) {
	c, err := s.verify(ctx, idToken, nonce)
	if err != nil {
		return Tokens{}, err
	}
	u, err := s.Users.ByIdentity(ctx, Google, c.Subject)
	if err != nil {
		return Tokens{}, err
	}
	return s.Sessions.Login(ctx, u)
}

// Register は、Google のアカウントで新しく登録する（パスワードなし）。利用者とひも付けは1つのトランザクションで作る
func (s *Service) Register(ctx context.Context, idToken, nonce, name, displayName string) (Tokens, error) {
	c, err := s.verify(ctx, idToken, nonce)
	if err != nil {
		return Tokens{}, err
	}
	var u User
	err = s.Users.Atomically(ctx, func(tx Tx) error {
		var err error
		if u, err = tx.CreateUser(name, displayName); err != nil {
			return err
		}
		return tx.AddIdentity(u.ID, Google, c.Subject, c.Email, c.EmailVerified) // 同じ Google のアカウントで、別の画面から先に登録されたら ErrIdentityTaken
	})
	if err != nil {
		return Tokens{}, err
	}
	return s.Sessions.Login(ctx, u)
}

// Link は、ログインしている本人に Google のアカウントをつなぐ。ID トークンは、つなぐために本人が Google でもう一度ログインして出したもの。同じひも付けがもうあれば何もしない
func (s *Service) Link(ctx context.Context, userID uuid.UUID, idToken, nonce string) error {
	c, err := s.verify(ctx, idToken, nonce)
	if err != nil {
		return err
	}
	owner, err := s.Users.Link(ctx, userID, Google, c.Subject, c.Email, c.EmailVerified)
	if err != nil {
		return err
	}
	if owner != userID {
		return ErrIdentityTaken
	}
	return nil
}

// Unlink は、ひも付けを外す。パスワードがなく、これが最後のログインの手段なら断る。ひも付けがなければ何もしない
func (s *Service) Unlink(ctx context.Context, userID uuid.UUID) error {
	return s.Users.Atomically(ctx, func(tx Tx) error {
		if err := tx.LockUser(userID); err != nil {
			return err
		}
		linked, err := tx.Linked(userID, Google)
		if err != nil || !linked {
			return err
		}
		hasPassword, err := tx.HasPassword(userID)
		if err != nil {
			return err
		}
		others, err := tx.CountIdentities(userID, Google)
		if err != nil {
			return err
		}
		if !hasPassword && others == 0 {
			return ErrLastLogin
		}
		return tx.DeleteIdentity(userID, Google)
	})
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) (Identities, error) {
	return s.Users.List(ctx, userID)
}

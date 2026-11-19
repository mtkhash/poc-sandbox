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
	Expires        time.Time // ID トークンの exp。使った nonce を覚えておく期限（day60 ステップ5）
}

// LogoutClaims は、Back-Channel Logout の logout token のうち使う値（day60 ステップ5）。Subject か SessionID のどちらかがある
type LogoutClaims struct {
	Issuer, Subject, SessionID, JTI string
	Expires                         time.Time // jti を覚えておく期限
}

// 1回だけ通す値の種類（day60 ステップ5。表 used_once の kind）
const (
	OnceNonce     = "nonce"
	OnceLogoutJTI = "logout_jti"
)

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
	// VerifyLogout は、IdP から直に届いた logout token を確かめる（day60 ステップ5。OpenID Back-Channel Logout 1.0 の 2.6）。エラーの包み方は Verify と同じ
	VerifyLogout(ctx context.Context, logoutToken string) (LogoutClaims, error)
}

// Users は、表に対する口。実装は adapter/pg
type Users interface {
	ByIdentity(ctx context.Context, provider, subject string) (User, error) // いなければ ErrNotFound
	// Link は、ひも付けを入れる。同じ (provider, subject) がもうあれば入れず、その持ち主を返す。自分にもう別のひも付けがあれば ErrHasIdentity
	Link(ctx context.Context, userID uuid.UUID, provider, subject, email string, emailVerified bool) (owner uuid.UUID, err error)
	List(ctx context.Context, userID uuid.UUID) (Identities, error)
	Atomically(ctx context.Context, f func(Tx) error) error
	// UseOnce は、値を使用済みにする。初めてなら true、もう使われていれば false（day60 ステップ5）。expires を過ぎた行は、掃除で消してよい
	UseOnce(ctx context.Context, kind, value string, expires time.Time) (bool, error)
	// EndSessions は、その人のログインを全部終わらせる（世代を進め、リフレッシュトークンを止める。day60 ステップ5）
	EndSessions(ctx context.Context, userID uuid.UUID) error
}

type Tx interface {
	CreateUser(name, displayName string) (User, error)                                       // パスワードなしの利用者。名前が使われていれば ErrNameTaken
	AddIdentity(userID uuid.UUID, provider, subject, email string, emailVerified bool) error // 使われていれば ErrIdentityTaken
	LockUser(userID uuid.UUID) error                                                         // その人のひも付けを同時に外す2つの操作が、互いを見えないまま両方通らないように
	HasPassword(userID uuid.UUID) (bool, error)
	CountIdentities(userID uuid.UUID, exceptProvider string) (int, error)
	Linked(userID uuid.UUID, provider string) (bool, error)
	DeleteIdentity(userID uuid.UUID, provider string) error
	UseOnce(kind, value string, expires time.Time) (bool, error) // Users.UseOnce と同じ。登録のトランザクションの中で使う（day60 ステップ5）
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
		return Tokens{}, err // まだ登録されていない（ErrNotFound）時は、nonce を使用済みにしない。BFF が同じ組で、名前を選ぶ画面から Register を呼ぶ
	}
	if err := s.useNonce(ctx, s.Users.UseOnce, nonce, c.Expires); err != nil {
		return Tokens{}, err
	}
	return s.Sessions.Login(ctx, u)
}

// useNonce は、nonce を使用済みにする（day60 ステップ5）。2回目は ErrInvalid。
// もぐのは、確かめが通った直後ではなく、ログイン・登録・ひも付けが成り立つ所。初めての人のログイン（404）や、名前が使われていた登録（409）では
// もがない（BFF が同じ組でやり直す）。確かめが通っても、まだ何も渡していないので、もがなくても使い回しの得にならない
func (s *Service) useNonce(ctx context.Context, use func(context.Context, string, string, time.Time) (bool, error), nonce string, expires time.Time) error {
	first, err := use(ctx, OnceNonce, nonce, expires)
	if err != nil {
		return err
	}
	if !first {
		slog.InfoContext(ctx, "google id token rejected", "err", "nonce が使用済みです")
		return ErrInvalid
	}
	return nil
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
		if err := tx.AddIdentity(u.ID, Google, c.Subject, c.Email, c.EmailVerified); err != nil {
			return err // 同じ Google のアカウントで、別の画面から先に登録されたら ErrIdentityTaken
		}
		// 同じトランザクションでもぐ（day60 ステップ5）。名前が使われていて戻した時は、nonce も使われていない
		return s.useNonce(ctx, func(_ context.Context, kind, v string, exp time.Time) (bool, error) { return tx.UseOnce(kind, v, exp) }, nonce, c.Expires)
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
	if err := s.useNonce(ctx, s.Users.UseOnce, nonce, c.Expires); err != nil {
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

// BackchannelLogout は、IdP から直に届いた logout token で、その人のこの SNS でのログインを終わらせる（day60 ステップ5）。
// 確かめられなければ ErrInvalid（400）。次の時は何もせずに nil（200）: 同じ jti の2回目（IdP の送り直し）、知らない sub、sid だけの token。
// sid だけの時は、この SNS が IdP のセッション（sid）とリフレッシュトークンの鎖を結び付けて覚えていないので、どのログインかを引けない。
// 終わらせるのは、その人の全部のログイン（Google 以外で入った分も）。どの鎖を Google で作ったかを覚えていないため。
// API キーは止めない: 本人が自分のスクリプトに渡した別の入口で、IdP のログインのセッションとは寿命が別（止めるなら本人が画面で取り消す）
func (s *Service) BackchannelLogout(ctx context.Context, logoutToken string) (ended bool, err error) {
	if s.IdP == nil {
		return false, ErrDisabled
	}
	c, err := s.IdP.VerifyLogout(ctx, logoutToken)
	switch {
	case errors.Is(err, ErrUnavailable):
		slog.WarnContext(ctx, "google", "err", err)
		return false, ErrUnavailable
	case err != nil:
		slog.InfoContext(ctx, "logout token rejected", "err", err)
		return false, ErrInvalid
	}
	first, err := s.Users.UseOnce(ctx, OnceLogoutJTI, c.Issuer+" "+c.JTI, c.Expires)
	if err != nil || !first {
		return false, err
	}
	if c.Subject == "" {
		return false, nil
	}
	u, err := s.Users.ByIdentity(ctx, Google, c.Subject)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, s.Users.EndSessions(ctx, u.ID)
}

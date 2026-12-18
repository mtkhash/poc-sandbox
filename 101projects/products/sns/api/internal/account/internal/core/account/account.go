// Package account は、登録・ログイン・リフレッシュトークン（day23・day31・day32）。day35 で core に移した。
// パスワードの検証と、トークンの署名（JWT）は adapter。ここに置くのは「どの順で何をするか」の決まり:
// 漏えい済みを断る → ハッシュ → 作る、回数を数えてから（ハッシュの前に）パスワードを確かめる、リフレッシュトークンは鎖で持つ、など
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"sns-api/internal/account/internal/core/token"

	"github.com/google/uuid"
)

var (
	ErrNameTaken       = errors.New("name taken")
	ErrNotFound        = errors.New("not found")
	ErrPasswordTooLong = errors.New("password too long") // bcrypt の上限（72バイト）を超える。day57 ステップ5 で argon2id にしてからは、今の adapter は返さない
	ErrBadCredentials  = errors.New("bad credentials")   // 名前かパスワードが違う（どちらかは言わない）
	ErrRefreshInvalid  = errors.New("refresh token invalid")
	ErrBadCode         = errors.New("bad code")       // 2 段目のコードが違う（day38）
	ErrTicketInvalid   = errors.New("ticket invalid") // 2 段目の切符が使えない（期限切れ・改ざん）
	// ErrBusy は、パスワードのハッシュを回す席が埋まっていて、待ちの上限を超えたこと（day57 ステップ6）。HTTP では 503 と Retry-After
	ErrBusy = errors.New("password hashing busy")
)

// MFARequiredError は、パスワードは通ったが 2 段目が要ること（day38）。Ticket は、パスワードが通ったことだけを言う短命の印で、
// アクセストークンとしては使えない。コードと一緒に LoginMFA へ渡す
type MFARequiredError struct {
	Ticket    string
	ExpiresIn int
}

func (e *MFARequiredError) Error() string { return "second factor required" }

// BreachedError は、漏えい済みのパスワードを断ったこと。Seen は漏えいのデータに出た回数
type BreachedError struct{ Seen int }

func (e *BreachedError) Error() string {
	return fmt.Sprintf("password breached (seen %d times)", e.Seen)
}

// TooManyError は、ログインの試行が多すぎること。Wait 待てば、また試せる
type TooManyError struct{ Wait time.Duration }

func (e *TooManyError) Error() string { return fmt.Sprintf("too many attempts, wait %s", e.Wait) }

type User struct {
	ID   uuid.UUID
	Name string
}

type Me struct {
	ID          uuid.UUID
	Name        string
	DisplayName string
	Bio         string
	IsPrivate   bool
	CreatedAt   time.Time
}

type NewUser struct {
	Name, DisplayName, Password string
	Email                       *string
}

// TokenPair は、アクセストークンとリフレッシュトークンの組。Device は、パスワードでログインした時だけ付く端末の印
type TokenPair struct {
	Access, Refresh string
	Device          *string
	ExpiresIn       int
}

type Users interface {
	Create(ctx context.Context, name, displayName, passwordHash string) (Me, error) // 名前が使われていれば ErrNameTaken
	Generation(ctx context.Context, id uuid.UUID) (int, error)                      // アクセストークンの世代（day32 ステップ4）
}

// Sessions は、リフレッシュトークンの鎖（同じログインから替え続けた一連のトークン）。実装は adapter/pg
type Sessions interface {
	Create(ctx context.Context, tokenHash []byte, userID, family uuid.UUID, expires time.Time) error
	RevokeChainOf(ctx context.Context, tokenHash []byte) error // そのトークンの鎖を、まだ止めていない分だけ止める
	Atomically(ctx context.Context, f func(SessionTx) error) error
}

// SessionTx は、1つのトランザクションの中でできる操作。「どれを・どの順で呼ぶか」は Refresh が決める
type SessionTx interface {
	Find(tokenHash []byte) (Refresh, bool, error) // 行をロックして読む（同じトークンを同時に2回替えさせない）
	RevokeChain(family uuid.UUID, now time.Time) error
	Use(tokenHash []byte, now time.Time) error
	Insert(tokenHash []byte, userID, family uuid.UUID, expires time.Time) error
	User(id uuid.UUID) (User, error)
}

// Refresh は、DB にあるリフレッシュトークンの1行
type Refresh struct {
	UserID, Family uuid.UUID
	Used, Revoked  bool
	Expires        time.Time
}

type Passwords interface {
	Hash(password string) (string, error)                                 // 作れなければ ErrPasswordTooLong など
	Check(ctx context.Context, name, password string) (User, bool, error) // いない名前・パスワードのない人は、合わない
}

// Pwned は、漏えい済みのパスワードを照らす口。使わない設定なら nil
type Pwned interface {
	Count(ctx context.Context, password string) (int, error)
}

// Limiter は、ログインの試行を数える口。trusted は、前にこの端末で成功した印がある時（名前ごとの上限を見ない）。0 なら試してよい
type Limiter interface {
	Allow(ctx context.Context, name, ip string, trusted bool) (wait time.Duration, err error)
}

// Tokens は、アクセストークン（JWT）と端末の印の作り方と確かめ方
type Tokens interface {
	Access(u User, generation int) (string, error)
	Device(name string) (string, error)
	Trusted(device *string, name string) bool
	Ticket(u User) (string, error)       // パスワードが通ったことを言う 5 分の印（day38）
	ParseTicket(raw string) (User, bool) // 署名・期限・用途（aud）が正しければ、その人
	TicketTTL() time.Duration
	AccessTTL() time.Duration
}

// Emails は、登録の時に書かれたメールの確認を始める口。実装は core/verify
type Emails interface {
	Start(ctx context.Context, u User, email, ip string) error
}

// MFA は、2 段階認証の口（day38）。実装は core/mfa。Service.MFA が nil なら、2 段目は使わない
type MFA interface {
	Enabled(ctx context.Context, id uuid.UUID) (bool, error)
	Check(ctx context.Context, id uuid.UUID, code string) (bool, error)
}

type Clock interface{ Now() time.Time }

type Service struct {
	Users      Users
	Sessions   Sessions
	Passwords  Passwords
	Pwned      Pwned
	Limiter    Limiter
	Tokens     Tokens
	Emails     Emails
	MFA        MFA
	Clock      Clock
	RefreshTTL time.Duration
	// 退会（day60 ステップ2）。Withdrawals が受け付け、AfterWithdraw が消す係を起こす（nil なら次の回を待つ）
	Withdrawals   Withdrawals
	AfterWithdraw func()
}

// Register は、利用者を作る。メールは確認が済むまで使わない（day32 ステップ2）。day31 は、そのまま users.email に入れ、使われていれば 409 を返したので、
// 打ち間違えた先の人がリセットで取れ、先に他人のメールで登録すれば本人が登録できず、409 で登録の有無も分かった
func (s *Service) Register(ctx context.Context, in NewUser, ip string) (Me, error) {
	// 漏えい済みのパスワードを断る（day31 ステップ3）。HIBP に届かない時は、登録を止めずに通し、ログに残す（よそが落ちると登録も止まる、にしない）
	if s.Pwned != nil {
		n, err := s.Pwned.Count(ctx, in.Password)
		if err != nil {
			slog.WarnContext(ctx, "pwned passwords unavailable", "err", err)
		} else if n > 0 {
			return Me{}, &BreachedError{Seen: n}
		}
	}
	hash, err := s.Passwords.Hash(in.Password)
	if err != nil {
		return Me{}, err
	}
	u, err := s.Users.Create(ctx, in.Name, in.DisplayName, hash)
	if err != nil {
		return Me{}, err
	}
	if in.Email != nil {
		if err := s.Emails.Start(ctx, User{ID: u.ID, Name: u.Name}, *in.Email, ip); err != nil {
			return Me{}, err
		}
	}
	return u, nil
}

// Login は、名前とパスワードでログインする。回数は、パスワードを確かめる前（bcrypt の前）に数える。
// いない名前も同じに数える（429 になるかどうかで、登録の有無が分からないように）
func (s *Service) Login(ctx context.Context, name, password string, device *string, ip string) (TokenPair, error) {
	trusted := s.Tokens.Trusted(device, name)
	wait, err := s.Limiter.Allow(ctx, name, ip, trusted)
	if err != nil {
		return TokenPair{}, err
	}
	if wait > 0 {
		slog.WarnContext(ctx, "login limited", "name", name, "ip", ip, "trusted_device", trusted, "retry_after", int(math.Ceil(wait.Seconds())))
		return TokenPair{}, &TooManyError{Wait: wait}
	}
	u, ok, err := s.Passwords.Check(ctx, name, password)
	if err != nil {
		return TokenPair{}, err
	}
	if !ok {
		return TokenPair{}, ErrBadCredentials
	}
	return s.Admit(ctx, u)
}

// Admit は、最初の要素（パスワード・Google）が確かめられた利用者を、ログインさせる。
// 2 段階認証を有効にした人には、まだトークンを渡さず、切符を返す（day38）。Google で入る人も同じ（day38 ステップ6。
// 最初は Google の側の確かめだけを信じていたが、この SNS で有効にした人は、その約束を期待している）
func (s *Service) Admit(ctx context.Context, u User) (TokenPair, error) {
	if s.MFA != nil {
		on, err := s.MFA.Enabled(ctx, u.ID)
		if err != nil {
			return TokenPair{}, err
		}
		if on {
			t, err := s.Tokens.Ticket(u)
			if err != nil {
				return TokenPair{}, err
			}
			return TokenPair{}, &MFARequiredError{Ticket: t, ExpiresIn: int(s.Tokens.TicketTTL().Seconds())}
		}
	}
	return s.openSession(ctx, u)
}

// Open は、署名を確かめたなど、本人と分かった利用者にトークンの組と端末の印を渡す（パスキーでのログイン。day38）。
// パスキーは本人確認つきの署名で 2 要素を満たすので、2 段目を聞かない
func (s *Service) Open(ctx context.Context, u User) (TokenPair, error) { return s.openSession(ctx, u) }

// openSession は、トークンの組と端末の印を渡す（パスワードだけで通った時と、2 段目を通した時で同じ）
func (s *Service) openSession(ctx context.Context, u User) (TokenPair, error) {
	pair, err := s.Session(ctx, u)
	if err != nil {
		return TokenPair{}, err
	}
	d, err := s.Tokens.Device(u.Name)
	if err != nil {
		return TokenPair{}, err
	}
	pair.Device = &d
	return pair, nil
}

// LoginMFA は、パスワードの後の 2 段目。切符の人に、6 桁のコードか回復コードを確かめてから、トークンを渡す。
// 回数は切符の持ち主ごとに別のバケツで数える（パスワードの試行と分けて、コードの総当たりを止める）。切符は期限内なら何度でも使えるので、数えるのはここ
func (s *Service) LoginMFA(ctx context.Context, ticket, code, ip string) (TokenPair, error) {
	u, ok := s.Tokens.ParseTicket(ticket)
	if !ok || s.MFA == nil {
		return TokenPair{}, ErrTicketInvalid
	}
	wait, err := s.Limiter.Allow(ctx, "mfa:"+u.Name, ip, false)
	if err != nil {
		return TokenPair{}, err
	}
	if wait > 0 {
		slog.WarnContext(ctx, "mfa limited", "name", u.Name, "ip", ip, "retry_after", int(math.Ceil(wait.Seconds())))
		return TokenPair{}, &TooManyError{Wait: wait}
	}
	ok, err = s.MFA.Check(ctx, u.ID, code)
	if err != nil {
		return TokenPair{}, err
	}
	if !ok {
		return TokenPair{}, ErrBadCode
	}
	return s.openSession(ctx, u)
}

// Session は、利用者にリフレッシュトークンの鎖を新しく作り、組を返す（名前とパスワード・Google で同じ）
func (s *Service) Session(ctx context.Context, u User) (TokenPair, error) {
	refresh, hash := token.New()
	if err := s.Sessions.Create(ctx, hash, u.ID, uuid.New(), s.Clock.Now().Add(s.RefreshTTL)); err != nil {
		return TokenPair{}, err
	}
	return s.pair(ctx, u, refresh)
}

// Refresh は、リフレッシュトークンを新しいものに替える。古いものは使用済みにする。
// 使用済みのものがもう一度来たら、盗まれたとみなして鎖ごと止める（その止めた記録は、断る応答でも残す）。使えなければ ErrRefreshInvalid
func (s *Service) Refresh(ctx context.Context, raw string) (TokenPair, error) {
	refresh, hash := token.New()
	old := token.Hash(raw)
	now := s.Clock.Now()
	var u User
	invalid := false
	err := s.Sessions.Atomically(ctx, func(tx SessionTx) error {
		r, ok, err := tx.Find(old)
		if err != nil {
			return err
		}
		switch {
		case !ok:
			invalid = true
		case r.Used && !r.Revoked:
			invalid = true
			return tx.RevokeChain(r.Family, now) // ここでエラーにしない（止めた記録を残すため、コミットする）
		case r.Used || r.Revoked || !now.Before(r.Expires):
			invalid = true
		default:
			if err := tx.Use(old, now); err != nil {
				return err
			}
			if err := tx.Insert(hash, r.UserID, r.Family, now.Add(s.RefreshTTL)); err != nil {
				return err
			}
			u, err = tx.User(r.UserID)
			return err
		}
		return nil
	})
	if err != nil {
		return TokenPair{}, err
	}
	if invalid {
		return TokenPair{}, ErrRefreshInvalid
	}
	return s.pair(ctx, u, refresh)
}

func (s *Service) Revoke(ctx context.Context, raw string) error {
	return s.Sessions.RevokeChainOf(ctx, token.Hash(raw))
}

// pair は、今の世代（day32 ステップ4）を入れたアクセストークンと、リフレッシュトークンの組
func (s *Service) pair(ctx context.Context, u User, refresh string) (TokenPair, error) {
	gen, err := s.Users.Generation(ctx, u.ID)
	if err != nil {
		return TokenPair{}, err
	}
	access, err := s.Tokens.Access(u, gen)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{Access: access, Refresh: refresh, ExpiresIn: int(s.Tokens.AccessTTL().Seconds())}, nil
}

// ---- 退会（day60 ステップ2） ----

// ErrNoPassword は、パスワードのない人（Google だけで登録）。今は退会の確かめ直しができない
var ErrNoPassword = errors.New("no password")

// Withdrawals は、退会の受け付け（day60 ステップ2）。実装は adapter/pg
type Withdrawals interface {
	HasPassword(ctx context.Context, id uuid.UUID) (bool, error)
	// Withdraw は、1つのトランザクションで、入口を全部閉じ（deleted_at・世代 +1・リフレッシュトークンと API キーの取り消し）、
	// 消す係への依頼（erasures）を書く。もう退会していれば ErrNotFound
	Withdraw(ctx context.Context, u User, now time.Time) error
}

// Withdraw は、パスワードで確かめ直してから退会を受け付ける。回数はログインと同じバケツで数える（総当たりの道にしない）。
// 中身はここでは消さない。消すのは erasure の係で、受け付けた時に Kick で起こす
func (s *Service) Withdraw(ctx context.Context, u User, password, ip string) error {
	wait, err := s.Limiter.Allow(ctx, u.Name, ip, false)
	if err != nil {
		return err
	}
	if wait > 0 {
		return &TooManyError{Wait: wait}
	}
	has, err := s.Withdrawals.HasPassword(ctx, u.ID)
	if err != nil {
		return err
	}
	if !has {
		return ErrNoPassword
	}
	got, ok, err := s.Passwords.Check(ctx, u.Name, password)
	if err != nil {
		return err
	}
	if !ok || got.ID != u.ID {
		return ErrBadCredentials
	}
	if err := s.Withdrawals.Withdraw(ctx, u, s.Clock.Now()); err != nil {
		return err
	}
	if s.AfterWithdraw != nil {
		s.AfterWithdraw()
	}
	return nil
}

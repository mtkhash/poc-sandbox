package verify

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound      = errors.New("not found")                  // Emails.OwnerOf がその人を見つけられなかった
	ErrInvalid       = errors.New("verification token invalid") // リンクが正しくない・期限切れ・使用済み・ほかの人のもの
	ErrEmailTaken    = errors.New("email taken")                // 確認待ちの間に、ほかの人が先に同じメールを確かめた
	ErrWrongPassword = errors.New("password wrong")             // メールを変える時の再確認で、パスワードが違う
)

// TooManyError は、パスワードの試行が多すぎること。Wait 待てば、また試せる
type TooManyError struct{ Wait time.Duration }

func (e *TooManyError) Error() string { return fmt.Sprintf("too many attempts, wait %s", e.Wait) }

type User struct {
	ID   uuid.UUID
	Name string
}

// Emails は、表に対する口。実装は adapter/pg
type Emails interface {
	OwnerOf(ctx context.Context, email string) (User, error) // 確認済みのメールの持ち主。いなければ ErrNotFound
	// CreateVerification は、確認待ちを作る。その人の前の確認待ちは使えなくする（打ち間違えて頼み直した時、古い方のリンクで確かめられないように。day32 ステップ3）
	CreateVerification(ctx context.Context, tokenHash []byte, userID uuid.UUID, email string, expires, now time.Time) error
	// Mine は、確認済みのメールと、いちばん新しい確認待ち（期限内・未使用）
	Mine(ctx context.Context, userID uuid.UUID, now time.Time) (email, pending string, err error)
	Atomically(ctx context.Context, f func(Tx) error) error
}

type Tx interface {
	// UseVerification は、トークンがその利用者のもので、期限内・未使用の時だけ使用済みにして、確認待ちのメールを返す。なければ ok=false
	UseVerification(tokenHash []byte, userID uuid.UUID, now time.Time) (email string, ok bool, err error)
	SetEmail(userID uuid.UUID, email string) error // 先に確かめた人がいれば ErrEmailTaken
	// ExpireVerifications は、その人のほかの確認待ちも使えなくする（古いリンクで、別のメールに替えられないように）
	ExpireVerifications(userID uuid.UUID, now time.Time) error
}

type Mailer interface {
	Send(to, subject, body string) error
}

// Passwords は、名前とパスワードが合うかを確かめる。合えばその人を返す
type Passwords interface {
	Check(ctx context.Context, name, password string) (User, bool, error)
}

// Limiter は、回数を数える口。0 なら通してよい。正ならそれだけ待つ。数える所に届かなければエラー
type Limiter interface {
	Allow(ctx context.Context, key, ip string) (wait time.Duration, err error)
}

type Clock interface{ Now() time.Time }

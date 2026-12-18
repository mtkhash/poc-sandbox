// Package verify は、メールの確認と変更（day32 ステップ2・3）。day35 で、HTTP・SQL・SMTP から切り離して core に移した。
// 確認で分かるのは「その受信箱を持つ人がリンクを開いた」ことだけで、「その人がアカウントの持ち主」までは分からない。
// 打ち間違えたメールの先の人もリンクを開けるので、確かめを通すのは、リンクを送った利用者としてログインしている時だけにする
package verify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sns-api/internal/account/internal/core/token"

	"github.com/google/uuid"
)

const TTL = 24 * time.Hour

type Service struct {
	Emails     Emails
	Mail       Mailer
	Passwords  Passwords
	MailLimit  Limiter // メールを送る回数（宛先ごと・IP ごと）。リセットと同じバケツ
	LoginLimit Limiter // パスワードの試行。ログインと同じバケツ
	Clock      Clock
	AppURL     string       // リンクの宛先（画面の場所）
	Async      func(func()) // nil なら go f()
}

// Start は、そのメールに確認のリンクを送る。そのメールがほかの人で確認済みなら、リンクは送らず、持ち主に知らせる。
// どちらでも呼んだ側には何も返さない（登録の応答から、そのメールの登録の有無が分からないように）
func (s *Service) Start(ctx context.Context, u User, email, ip string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	// このメールへの送信は、リセットと同じバケツで数える（登録をくり返して、相手のメールを埋めるのを止める）
	wait, err := s.MailLimit.Allow(ctx, email, ip)
	if err != nil {
		return err
	}
	if wait > 0 {
		slog.WarnContext(ctx, "mail limited", "ip", ip)
		return nil
	}
	owner, err := s.Emails.OwnerOf(ctx, email)
	switch {
	case err == nil && owner.ID != u.ID:
		s.sendLater(ctx, email, "このメールを使おうとした人がいます",
			fmt.Sprintf("@%s が、このメールを登録・変更に使おうとしました。このメールはもう @%s で確認済みなので、使いません。\n\n心当たりがなければ、このメールは無視してください。\n", u.Name, owner.Name))
		return nil
	case err == nil:
		return nil // もう自分のメールとして確認済み
	case !errors.Is(err, ErrNotFound):
		return err
	}
	tok, hash := token.New()
	now := s.Clock.Now()
	if err := s.Emails.CreateVerification(ctx, hash, u.ID, email, now.Add(TTL), now); err != nil {
		return err
	}
	s.sendLater(ctx, email, "メールの確認",
		fmt.Sprintf("@%s のメールの確認です。%d時間以内に次のリンクを開き、@%s でログインして確かめてください。\n\n%s/verify-email#token=%s\n\n心当たりがなければ、このメールは無視してください。このメールは使われません。\n", u.Name, int(TTL.Hours()), u.Name, s.AppURL, tok))
	return nil
}

// Confirm は、userID（リンクを開いてログインしている人）の確認待ちを確かめる。ErrInvalid・ErrEmailTaken を返しうる
func (s *Service) Confirm(ctx context.Context, userID uuid.UUID, tok string) error {
	now := s.Clock.Now()
	return s.Emails.Atomically(ctx, func(tx Tx) error {
		email, ok, err := tx.UseVerification(token.Hash(tok), userID, now)
		if err != nil {
			return err
		}
		if !ok {
			return ErrInvalid
		}
		if err := tx.SetEmail(userID, email); err != nil {
			return err // 確認待ちの間に、ほかの人が先に確かめた
		}
		return tx.ExpireVerifications(userID, now)
	})
}

// Change は、パスワードでもう一度本人を確かめてから、新しいメールに確認のリンクを送る。
// メールはリセットの宛先なので、ログインの状態だけで変えられると、盗まれたセッションから攻撃者のメールに替え、
// その後はリセットでいつでもパスワードを決め直せる（セッションの期限が切れても、乗っ取りが続く）
func (s *Service) Change(ctx context.Context, who User, newEmail, password, ip string) error {
	// パスワードの試行は、ログインと同じバケツで数える（盗んだセッションから、パスワードを総当たりされないように）
	wait, err := s.LoginLimit.Allow(ctx, who.Name, ip)
	if err != nil {
		return err
	}
	if wait > 0 {
		return &TooManyError{Wait: wait}
	}
	u, ok, err := s.Passwords.Check(ctx, who.Name, password)
	if err != nil {
		return err
	}
	if !ok {
		return ErrWrongPassword
	}
	old, _, err := s.Emails.Mine(ctx, who.ID, s.Clock.Now())
	if err != nil {
		return err
	}
	next := strings.ToLower(strings.TrimSpace(newEmail))
	if err := s.Start(ctx, u, next, ip); err != nil {
		return err
	}
	if old != "" && old != next {
		s.sendLater(ctx, old, "メールの変更が頼まれました",
			fmt.Sprintf("@%s のメールを %s に変える依頼がありました。新しいメールで確かめるまでは、このメールのままです。\n\n心当たりがなければ、パスワードを替えてください。\n", u.Name, next))
	}
	return nil
}

// Mine は、確認済みのメールと、確認待ちのメール（どちらも、なければ空）
func (s *Service) Mine(ctx context.Context, userID uuid.UUID) (email, pending string, err error) {
	return s.Emails.Mine(ctx, userID, s.Clock.Now())
}

// sendLater は、応答の後にメールを送る。リクエストの ctx は応答で切れるので、切れない ctx で送る（day28 の判定し直しと同じ）
func (s *Service) sendLater(ctx context.Context, to, subject, body string) {
	ctx = context.WithoutCancel(ctx)
	send := func() {
		if err := s.Mail.Send(to, subject, body); err != nil {
			slog.ErrorContext(ctx, "mail", "err", err)
		}
	}
	if s.Async != nil {
		s.Async(send)
		return
	}
	go send()
}

// Package service は、ビジネスロジック層。HTTP も SQL も知らない。
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"arch/layered/repository"
)

const TTL = 30 * time.Minute

type Mailer interface {
	Send(to, subject, body string) error
}
type Pwned interface {
	Count(ctx context.Context, pw string) (int, error)
}
type Limiter interface {
	Allow(ctx context.Context, email, ip string) (bool, error)
}
type Clock interface{ Now() time.Time }

type Outcome int

const (
	OK Outcome = iota
	Invalid
	Breached
)

type Service struct {
	Repo    repository.Repository
	Mail    Mailer
	Pwned   Pwned
	Limiter Limiter
	Clock   Clock
	AppURL  string
	Async   func(func())                 // 本番は go f()。応答の後に送る（時間で登録の有無が分からないように）
	Hash    func(string) (string, error) // パスワードのハッシュ
}

func (s *Service) Request(ctx context.Context, email, ip string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	ok, err := s.Limiter.Allow(ctx, email, ip)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	u, err := s.Repo.UserByEmail(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	token, hash := newToken()
	if err := s.Repo.CreateReset(ctx, hash, u.ID, s.Clock.Now().Add(TTL)); err != nil {
		return err
	}
	link := s.AppURL + "/reset/confirm#token=" + token
	s.send(email, "パスワードのリセット", fmt.Sprintf("@%s のパスワードを替えるには、30分以内に次のリンクを開いてください（1回だけ使えます）。\n\n%s\n", u.Name, link))
	return nil
}

func (s *Service) Confirm(ctx context.Context, token, password string) (Outcome, error) {
	if n, err := s.Pwned.Count(ctx, password); err != nil {
		slog.WarnContext(ctx, "pwned passwords unavailable", "err", err)
	} else if n > 0 {
		return Breached, nil
	}
	hash, err := s.Hash(password)
	if err != nil {
		return Invalid, nil
	}
	used, err := s.Repo.UseReset(ctx, hashToken(token), hash, s.Clock.Now())
	if errors.Is(err, repository.ErrInvalid) {
		return Invalid, nil
	}
	if err != nil {
		return 0, err
	}
	body := "パスワードのリセットで、パスワードが変わりました。ほかの端末のログインは止めました。\n"
	if used.RevokedAPIKeys > 0 {
		body += fmt.Sprintf("API キー %d 個も止めました。\n", used.RevokedAPIKeys)
	}
	s.send(used.User.Email, "パスワードが変わりました", body)
	return OK, nil
}

func (s *Service) send(to, subject, body string) {
	s.Async(func() {
		if err := s.Mail.Send(to, subject, body); err != nil {
			slog.Error("mail", "err", err)
		}
	})
}

func newToken() (string, []byte) {
	b := make([]byte, 32)
	rand.Read(b)
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

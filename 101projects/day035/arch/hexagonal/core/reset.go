package core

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
)

const TTL = 30 * time.Minute

type Outcome int

const (
	OK Outcome = iota
	Invalid
	Breached
)

type Core struct {
	Users   Users
	Mail    Mailer
	Pwned   Pwned
	Limiter Limiter
	Clock   Clock
	AppURL  string
	Async   func(func())
	Hash    func(string) (string, error)
}

func (c *Core) RequestReset(ctx context.Context, email, ip string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	ok, err := c.Limiter.Allow(ctx, email, ip)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	u, err := c.Users.ByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		return nil // いない人にも同じ応答
	}
	if err != nil {
		return err
	}
	token, hash := newToken()
	if err := c.Users.CreateReset(ctx, hash, u.ID, c.Clock.Now().Add(TTL)); err != nil {
		return err
	}
	link := c.AppURL + "/reset/confirm#token=" + token
	c.send(email, "パスワードのリセット", fmt.Sprintf("@%s のパスワードを替えるには、30分以内に次のリンクを開いてください（1回だけ使えます）。\n\n%s\n", u.Name, link))
	return nil
}

func (c *Core) ConfirmReset(ctx context.Context, token, password string) (Outcome, error) {
	if n, err := c.Pwned.Count(ctx, password); err != nil {
		slog.WarnContext(ctx, "pwned passwords unavailable", "err", err)
	} else if n > 0 {
		return Breached, nil
	}
	hash, err := c.Hash(password)
	if err != nil {
		return Invalid, nil
	}
	now := c.Clock.Now()
	var user User
	var keys int64
	err = c.Users.Atomically(ctx, func(tx Tx) error {
		id, ok, err := tx.UseReset(hashToken(token), now)
		if err != nil {
			return err
		}
		if !ok {
			return errInvalid
		}
		// リセットで起きること（決まり）。ここに並べて読める
		if user, err = tx.SetPassword(id, hash); err != nil {
			return err
		}
		if err := tx.BumpGeneration(id); err != nil { // ほかの端末のアクセストークンを次のリクエストから断る
			return err
		}
		if err := tx.ExpireOtherResets(id, now); err != nil {
			return err
		}
		if err := tx.RevokeRefreshTokens(id, now); err != nil {
			return err
		}
		keys, err = tx.RevokeAPIKeys(id, now) // 乗っ取った人が作ったキーで使い続けられないように
		return err
	})
	if errors.Is(err, errInvalid) {
		return Invalid, nil
	}
	if err != nil {
		return 0, err
	}
	body := "パスワードのリセットで、パスワードが変わりました。ほかの端末のログインは止めました。\n"
	if keys > 0 {
		body += fmt.Sprintf("API キー %d 個も止めました。\n", keys)
	}
	c.send(user.Email, "パスワードが変わりました", body)
	return OK, nil
}

var errInvalid = errors.New("reset token invalid")

func (c *Core) send(to, subject, body string) {
	c.Async(func() {
		if err := c.Mail.Send(to, subject, body); err != nil {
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

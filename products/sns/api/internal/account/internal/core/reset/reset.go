// Package reset は、パスワードのリセット（day31 ステップ4）。day35 で、HTTP・SQL・SMTP から切り離して core に移した。
// リセットの口は、パスワードを知らない人がアカウントを取り戻す道なので、そのまま乗っ取りの入口にもなる。
// 守ること: 登録の有無を言わない（応答も時間も）・リンクは推測できず、期限内に1回だけ・宛先は設定から作る・替えたら古いログインを止める。
// 宛先は users.email（確認が済んだメールだけ。day32）
package reset

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sns-api/internal/account/internal/core/token"
)

const TTL = 30 * time.Minute

type Outcome int

const (
	OK       Outcome = iota
	Invalid          // リンクが正しくない・期限切れ・使用済み・パスワードが作れない
	Breached         // 漏えい済みのパスワード。Result.Seen に出た回数
)

type Result struct {
	Outcome Outcome
	Seen    int
}

type Service struct {
	Users     Users
	Mail      Mailer
	Pwned     Pwned // nil なら照らさない
	Passwords Passwords
	Limiter   Limiter
	Clock     Clock
	AppURL    string       // リンクの宛先（画面の場所）
	Async     func(func()) // nil なら go f()。テストでは、その場で動かす
}

func (s *Service) Request(ctx context.Context, email, ip string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	// 同じメール・同じ IP から続けて頼まれたら、黙って送らない（相手のメールを埋める嫌がらせを止める。いない人でも同じに数える）
	wait, err := s.Limiter.Allow(ctx, email, ip)
	if err != nil {
		return err
	}
	if wait > 0 {
		slog.WarnContext(ctx, "reset limited", "ip", ip)
		return nil
	}
	u, err := s.Users.ByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	tok, hash := token.New()
	if err := s.Users.CreateReset(ctx, hash, u.ID, s.Clock.Now().Add(TTL)); err != nil {
		return err
	}
	// リンクの宛先は設定の AppURL から作る。リクエストの Host から作ると、Host を書き換えた依頼で、攻撃者のサイトへのリンクが本人に届く。
	// トークンは # の後ろ（フラグメント）に置く。ブラウザはフラグメントをサーバーに送らないので、nginx・Next.js のアクセスログに残らない
	link := s.AppURL + "/reset/confirm#token=" + tok
	s.sendLater(ctx, email, "パスワードのリセット",
		fmt.Sprintf("@%s のパスワードを替えるには、%d分以内に次のリンクを開いてください（1回だけ使えます）。\n\n%s\n\n心当たりがなければ、このメールは無視してください。パスワードは変わりません。\n", u.Name, int(TTL.Minutes()), link))
	return nil
}

func (s *Service) Confirm(ctx context.Context, tok, password string) (Result, error) {
	if s.Pwned != nil {
		n, err := s.Pwned.Count(ctx, password)
		if err != nil {
			slog.WarnContext(ctx, "pwned passwords unavailable", "err", err)
		} else if n > 0 {
			return Result{Outcome: Breached, Seen: n}, nil
		}
	}
	hash, err := s.Passwords.Hash(password)
	if err != nil {
		// day57 ステップ6: argon2id（ステップ5）には 72 バイトの上限がないので、ここに来るのはハッシュの席が埋まっていた時（503）か乱数の失敗。
		// 切符を使う前なので、同じ切符でやり直せる
		return Result{}, err
	}
	now := s.Clock.Now()
	var u User
	var keys int64
	err = s.Users.Atomically(ctx, func(tx Tx) error {
		id, ok, err := tx.UseReset(token.Hash(tok), now)
		if err != nil {
			return err
		}
		if !ok {
			return errInvalid
		}
		// リセットで起きること（決まり）。ここに並べて読める
		if u, err = tx.SetPassword(id, hash); err != nil {
			return err
		}
		// 世代を進めて、ほかの端末のアクセストークンも次のリクエストから断る（day32 ステップ4）
		if err := tx.BumpGeneration(id); err != nil {
			return err
		}
		if err := tx.ExpireOtherResets(id, now); err != nil {
			return err
		}
		if err := tx.RevokeRefreshTokens(id, now); err != nil {
			return err
		}
		// API キーも止める。乗っ取った人がキーを作っていると、パスワードを替えてもキーで使い続けられた（期限がないので、ずっと）。
		// 正しく使っていた連携も止まるので、メールで知らせて作り直してもらう
		keys, err = tx.RevokeAPIKeys(id, now)
		return err
	})
	if errors.Is(err, errInvalid) {
		return Result{Outcome: Invalid}, nil
	}
	if err != nil {
		return Result{}, err
	}
	slog.InfoContext(ctx, "password reset", "user", u.ID, "revoked_api_keys", keys)
	body := "パスワードのリセットで、パスワードが変わりました。ほかの端末のログインは止めました。\n"
	if keys > 0 {
		body += fmt.Sprintf("API キー %d 個も止めました。使っていた連携は、設定でキーを作り直してください。\n", keys)
	}
	s.sendLater(ctx, u.Email, "パスワードが変わりました", body+"\n心当たりがなければ、すぐにもう一度リセットしてください。\n")
	return Result{Outcome: OK}, nil
}

var errInvalid = errors.New("reset token invalid")

// sendLater は、応答の後にメールを送る。リクエストの ctx は応答で切れるので、切れない ctx で送る（day28 の判定し直しと同じ）。
// 応答の前に送ると、いる人のメールだけ SMTP の往復の分だけ遅く返り、時間で登録の有無が分かった（day31 ステップ4: 中央値 3.2ms 対 1.1ms）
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

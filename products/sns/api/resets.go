package main

// パスワードのリセット（day31 ステップ4）。
// リセットの口は、パスワードを知らない人がアカウントを取り戻す道なので、そのまま乗っ取りの入口にもなる。
// 守ること: 登録の有無を言わない（応答も時間も）・リンクは推測できず、期限内に1回だけ・宛先は設定から作る・替えたら古いログインを止める。
// 宛先は users.email（確認が済んだメールだけ。day32）

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/smtp"
	"strings"
	"time"

	"sns-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const resetTTL = 30 * time.Minute

// mailer は、メールを SMTP で送る。手元では Mailpit（受けるだけで、外には送らない）
type mailer struct {
	addr string // mailpit:1025
	from string
}

func (m *mailer) send(to, subject, body string) error {
	msg := "From: " + m.from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("UTF-8", subject) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	return smtp.SendMail(m.addr, nil, m.from, []string{to}, []byte(msg))
}

// sendLater は、応答の後にメールを送る。リクエストの ctx は応答で切れるので、切れない ctx で送る（day28 の判定し直しと同じ）。
// 応答の前に送ると、いる人のメールだけ SMTP の往復の分だけ遅く返り、時間で登録の有無が分かった（day31 ステップ4: 中央値 3.2ms 対 1.1ms）
func (s *server) sendLater(ctx context.Context, to, subject, body string) {
	go func() {
		if err := s.mail.send(to, subject, body); err != nil {
			slog.ErrorContext(ctx, "mail", "err", err)
		}
	}()
}

func (s *server) RequestPasswordReset(ctx context.Context, req oapi.RequestPasswordResetRequestObject) (oapi.RequestPasswordResetResponseObject, error) {
	email := strings.ToLower(strings.TrimSpace(req.Body.Email))
	// 同じメール・同じ IP から続けて頼まれたら、黙って送らない（相手のメールを埋める嫌がらせを止める。いない人でも同じに数える）
	wait, err := s.mails.allow(ctx, email, clientIP(ctx), false)
	if err != nil {
		return nil, err
	}
	if wait > 0 {
		slog.WarnContext(ctx, "reset limited", "ip", clientIP(ctx))
		return oapi.RequestPasswordReset202Response{}, nil
	}
	u, err := s.store.userByEmail(ctx, email)
	if errors.Is(err, errNotFound) {
		return oapi.RequestPasswordReset202Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	token, hash := newToken()
	if err := s.store.createPasswordReset(ctx, hash, u.Id, time.Now().Add(resetTTL)); err != nil {
		return nil, err
	}
	// リンクの宛先は設定の APP_URL から作る。リクエストの Host から作ると、Host を書き換えた依頼で、攻撃者のサイトへのリンクが本人に届く。
	// トークンは # の後ろ（フラグメント）に置く。ブラウザはフラグメントをサーバーに送らないので、nginx・Next.js のアクセスログに残らない
	link := s.appURL + "/reset/confirm#token=" + token
	s.sendLater(context.WithoutCancel(ctx), email, "パスワードのリセット",
		fmt.Sprintf("@%s のパスワードを替えるには、30分以内に次のリンクを開いてください（1回だけ使えます）。\n\n%s\n\n心当たりがなければ、このメールは無視してください。パスワードは変わりません。\n", u.Name, link))
	return oapi.RequestPasswordReset202Response{}, nil
}

func (s *server) ConfirmPasswordReset(ctx context.Context, req oapi.ConfirmPasswordResetRequestObject) (oapi.ConfirmPasswordResetResponseObject, error) {
	invalid := oapi.ConfirmPasswordReset400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("token", "リンクが正しくないか、期限が切れたか、もう使われています")}
	if s.pwned != nil {
		n, err := s.pwned.count(ctx, normalizePassword(req.Body.Password))
		if err != nil {
			slog.WarnContext(ctx, "pwned passwords unavailable", "err", err)
		} else if n > 0 {
			return oapi.ConfirmPasswordReset422ApplicationProblemPlusJSONResponse{PasswordBreachedApplicationProblemPlusJSONResponse: oapi.PasswordBreachedApplicationProblemPlusJSONResponse(
				problem(422, "Unprocessable Content", fmt.Sprintf("このパスワードは、過去の漏えいのデータに %d 回出ています。ほかの人も試せるので、別のものにしてください", n)))}, nil
		}
	}
	hash, err := hashPassword(req.Body.Password)
	if err != nil {
		return invalid, nil // 72バイトを超える（NewPassword の64文字でも、絵文字などで超えうる）
	}
	u, email, keys, err := s.store.usePasswordReset(ctx, hashToken(req.Body.Token), hash)
	if errors.Is(err, errResetInvalid) {
		return invalid, nil
	}
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "password reset", "user", u, "revoked_api_keys", keys)
	body := "パスワードのリセットで、パスワードが変わりました。ほかの端末のログインは止めました。\n"
	if keys > 0 {
		body += fmt.Sprintf("API キー %d 個も止めました。使っていた連携は、設定でキーを作り直してください。\n", keys)
	}
	s.sendLater(context.WithoutCancel(ctx), email, "パスワードが変わりました", body+"\n心当たりがなければ、すぐにもう一度リセットしてください。\n")
	return oapi.ConfirmPasswordReset204Response{}, nil
}

// ---- 表 ----

var errResetInvalid = errors.New("reset token invalid")

func (s *store) userByEmail(ctx context.Context, email string) (oapi.Me, error) {
	return scanMe(s.pool.QueryRow(ctx, `SELECT `+meColumns+` FROM users WHERE lower(email) = $1`, email))
}

func (s *store) createPasswordReset(ctx context.Context, tokenHash []byte, userID uuid.UUID, expires time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expires)
	return err
}

// usePasswordReset は、1つのトランザクションで、トークンを使用済みにしてパスワードを替え、ほかのリセット・リフレッシュトークン・API キーを止める。止めた API キーの数を返す。
// 使用済みにするのは「期限内で、まだ使っていない」行だけ（UPDATE ... WHERE used_at IS NULL）。同じリンクを同時に2回送っても、
// 行のロックで片方だけが行を得る（先に見てから書く形にすると、2つとも「未使用」を見て両方通りうる）
func (s *store) usePasswordReset(ctx context.Context, tokenHash []byte, passwordHash string) (uuid.UUID, string, int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, "", 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id uuid.UUID
	err = tx.QueryRow(ctx, `UPDATE password_resets SET used_at = now() WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now() RETURNING user_id`, tokenHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", 0, errResetInvalid
	}
	if err != nil {
		return uuid.Nil, "", 0, err
	}
	var email string
	// 世代を進めて、ほかの端末のアクセストークンも次のリクエストから断る（day32 ステップ4）
	if err := tx.QueryRow(ctx, `UPDATE users SET password_hash = $2, token_generation = token_generation + 1 WHERE id = $1 RETURNING email`, id, passwordHash).Scan(&email); err != nil {
		return uuid.Nil, "", 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE password_resets SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, id); err != nil {
		return uuid.Nil, "", 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id); err != nil {
		return uuid.Nil, "", 0, err
	}
	// API キーも止める。乗っ取った人がキーを作っていると、パスワードを替えてもキーで使い続けられた（期限がないので、ずっと）。
	// 正しく使っていた連携も止まるので、メールで知らせて作り直してもらう
	tag, err := tx.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return uuid.Nil, "", 0, err
	}
	return id, email, tag.RowsAffected(), tx.Commit(ctx)
}

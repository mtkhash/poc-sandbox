package main

// メールの確認（day32 ステップ2）。
// 確認で分かるのは「その受信箱を持つ人がリンクを開いた」ことだけで、「その人がアカウントの持ち主」までは分からない。
// 打ち間違えたメールの先の人もリンクを開けるので、確かめを通すのは、リンクを送った利用者としてログインしている時だけにする

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sns-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const verifyTTL = 24 * time.Hour

var (
	errVerifyInvalid = errors.New("verification token invalid")
	errEmailTaken    = errors.New("email taken")
)

// startVerification は、そのメールに確認のリンクを送る。そのメールがほかの人で確認済みなら、リンクは送らず、持ち主に知らせる。
// どちらでも呼んだ側には何も返さない（登録の応答から、そのメールの登録の有無が分からないように）
func (s *server) startVerification(ctx context.Context, u oapi.Me, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	// このメールへの送信は、リセットと同じバケツで数える（登録をくり返して、相手のメールを埋めるのを止める）
	wait, err := s.mails.allow(ctx, email, clientIP(ctx), false)
	if err != nil {
		return err
	}
	if wait > 0 {
		slog.WarnContext(ctx, "mail limited", "ip", clientIP(ctx))
		return nil
	}
	owner, err := s.store.userByEmail(ctx, email)
	switch {
	case err == nil && owner.Id != u.Id:
		s.sendLater(context.WithoutCancel(ctx), email, "このメールを使おうとした人がいます",
			fmt.Sprintf("@%s が、このメールを登録・変更に使おうとしました。このメールはもう @%s で確認済みなので、使いません。\n\n心当たりがなければ、このメールは無視してください。\n", u.Name, owner.Name))
		return nil
	case err == nil:
		return nil // もう自分のメールとして確認済み
	case !errors.Is(err, errNotFound):
		return err
	}
	token, hash := newToken()
	if err := s.store.createEmailVerification(ctx, hash, u.Id, email, time.Now().Add(verifyTTL)); err != nil {
		return err
	}
	s.sendLater(context.WithoutCancel(ctx), email, "メールの確認",
		fmt.Sprintf("@%s のメールの確認です。24時間以内に次のリンクを開き、@%s でログインして確かめてください。\n\n%s/verify-email#token=%s\n\n心当たりがなければ、このメールは無視してください。このメールは使われません。\n", u.Name, u.Name, s.appURL, token))
	return nil
}

func (s *server) ConfirmEmailVerification(ctx context.Context, req oapi.ConfirmEmailVerificationRequestObject) (oapi.ConfirmEmailVerificationResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	err = s.store.useEmailVerification(ctx, hashToken(req.Body.Token), p.id)
	if errors.Is(err, errVerifyInvalid) {
		// 別の人のリンク・期限切れ・使用済みを分けて言わない
		return oapi.ConfirmEmailVerification400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("token", "リンクが正しくないか、期限が切れたか、もう使われているか、ほかのアカウントのものです")}, nil
	}
	if errors.Is(err, errEmailTaken) {
		return oapi.ConfirmEmailVerification409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: conflict("そのメールは、ほかのアカウントで確認済みです")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.ConfirmEmailVerification204Response{}, nil
}

// ---- 表 ----

// createEmailVerification は、確認待ちを作る。その人の前の確認待ちは使えなくする（打ち間違えて頼み直した時、古い方のリンクで確かめられないように。day32 ステップ3）
func (s *store) createEmailVerification(ctx context.Context, tokenHash []byte, userID uuid.UUID, email string, expires time.Time) error {
	_, err := s.pool.Exec(ctx, `WITH old AS (UPDATE email_verifications SET used_at = now() WHERE user_id = $2 AND used_at IS NULL)
		INSERT INTO email_verifications (token_hash, user_id, email, expires_at) VALUES ($1, $2, $3, $4)`, tokenHash, userID, email, expires)
	return err
}

// useEmailVerification は、トークンがその利用者のもので、期限内・未使用の時だけ使用済みにし、メールを確認済みにする。
// ほかの確認待ちも使えなくする（古いリンクで、別のメールに替えられないように）
func (s *store) useEmailVerification(ctx context.Context, tokenHash []byte, userID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var email string
	err = tx.QueryRow(ctx, `UPDATE email_verifications SET used_at = now()
		WHERE token_hash = $1 AND user_id = $2 AND used_at IS NULL AND expires_at > now() RETURNING email`, tokenHash, userID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return errVerifyInvalid
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE users SET email = $2 WHERE id = $1`, userID, email)
	if isUnique(err, "users_email") {
		return errEmailTaken // 確認待ちの間に、ほかの人が先に確かめた
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- メールを変える（day32 ステップ3） ----

// ChangeMyEmail は、パスワードでもう一度本人を確かめてから、新しいメールに確認のリンクを送る。
// メールはリセットの宛先なので、ログインの状態だけで変えられると、盗まれたセッションから攻撃者のメールに替え、
// その後はリセットでいつでもパスワードを決め直せる（セッションの期限が切れても、乗っ取りが続く）
func (s *server) ChangeMyEmail(ctx context.Context, req oapi.ChangeMyEmailRequestObject) (oapi.ChangeMyEmailResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	// パスワードの試行は、ログインと同じバケツで数える（盗んだセッションから、パスワードを総当たりされないように）
	wait, err := s.logins.allow(ctx, p.name, clientIP(ctx), false)
	if err != nil {
		return nil, err
	}
	if wait > 0 {
		secs := int(wait.Seconds()) + 1
		return oapi.ChangeMyEmail429ApplicationProblemPlusJSONResponse{LoginTooManyRequestsApplicationProblemPlusJSONResponse: oapi.LoginTooManyRequestsApplicationProblemPlusJSONResponse{
			Body:    problem(429, "Too Many Requests", fmt.Sprintf("試行が多すぎます。%d 秒待ってください", secs)),
			Headers: oapi.LoginTooManyRequestsResponseHeaders{RetryAfter: &secs},
		}}, nil
	}
	u, ok, err := checkPassword(ctx, s.store, p.name, req.Body.Password)
	if err != nil {
		return nil, err
	}
	if !ok {
		return oapi.ChangeMyEmail403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("パスワードが違います")}, nil
	}
	old, _, err := s.store.myEmail(ctx, p.id)
	if err != nil {
		return nil, err
	}
	next := strings.ToLower(strings.TrimSpace(req.Body.Email))
	if err := s.startVerification(ctx, u, next); err != nil {
		return nil, err
	}
	if old != "" && old != next {
		s.sendLater(context.WithoutCancel(ctx), old, "メールの変更が頼まれました",
			fmt.Sprintf("@%s のメールを %s に変える依頼がありました。新しいメールで確かめるまでは、このメールのままです。\n\n心当たりがなければ、パスワードを替えてください。\n", u.Name, next))
	}
	return oapi.ChangeMyEmail202Response{}, nil
}

func (s *server) GetMyEmail(ctx context.Context, _ oapi.GetMyEmailRequestObject) (oapi.GetMyEmailResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	email, pending, err := s.store.myEmail(ctx, p.id)
	if err != nil {
		return nil, err
	}
	var out oapi.MyEmail
	if email != "" {
		out.Email = &email
	}
	if pending != "" {
		out.Pending = &pending
	}
	return oapi.GetMyEmail200JSONResponse(out), nil
}

// myEmail は、確認済みのメールと、いちばん新しい確認待ち（期限内・未使用）
func (s *store) myEmail(ctx context.Context, userID uuid.UUID) (string, string, error) {
	var email, pending string
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(u.email, ''), COALESCE((
		SELECT v.email FROM email_verifications v
		 WHERE v.user_id = u.id AND v.used_at IS NULL AND v.expires_at > now() ORDER BY v.created_at DESC LIMIT 1), '')
		FROM users u WHERE u.id = $1`, userID).Scan(&email, &pending)
	return email, pending, err
}

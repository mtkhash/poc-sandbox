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
	if wait := s.mails.allow(email, clientIP(ctx), false); wait > 0 {
		slog.WarnContext(ctx, "mail limited", "ip", clientIP(ctx))
		return nil
	}
	owner, err := s.store.userByEmail(ctx, email)
	switch {
	case err == nil && owner.Id != u.Id:
		s.sendLater(context.WithoutCancel(ctx), email, "このメールで登録しようとした人がいます",
			fmt.Sprintf("このメールで、新しい登録（@%s）がありました。このメールはもう @%s で確認済みなので、新しい登録には使いません。\n\n心当たりがなければ、このメールは無視してください。\n", u.Name, owner.Name))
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

func (s *store) createEmailVerification(ctx context.Context, tokenHash []byte, userID uuid.UUID, email string, expires time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO email_verifications (token_hash, user_id, email, expires_at) VALUES ($1, $2, $3, $4)`, tokenHash, userID, email, expires)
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

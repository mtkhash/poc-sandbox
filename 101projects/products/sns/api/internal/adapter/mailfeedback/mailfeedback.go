// Package mailfeedback は、SES の bounce と苦情の知らせを受けて、その宛先へ送るのをやめる（day95 ステップ3）。
// SES → Amazon SNS（topic）→ SQS に溜まった知らせを、Poller が取りに行く（手元の Go は外から呼べないので、webhook ではなく取りに行く）
package mailfeedback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSuppressed は、止めた宛先に送ろうとした時に返す
var ErrSuppressed = errors.New("mailfeedback: 止めた宛先")

type Store struct{ Pool *pgxpool.Pool }

// Reason は、止めた理由（止めていなければ空）
func (s *Store) Reason(ctx context.Context, email string) (string, error) {
	var r string
	err := s.Pool.QueryRow(ctx, `SELECT reason FROM mail_suppressions WHERE email = $1`, strings.ToLower(email)).Scan(&r)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return r, err
}

// Add は、宛先を止める。苦情は bounce より強い理由として上書きする
func (s *Store) Add(ctx context.Context, email, reason, detail string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO mail_suppressions (email, reason, detail) VALUES ($1, $2, $3)
		ON CONFLICT (email) DO UPDATE SET reason = EXCLUDED.reason, detail = EXCLUDED.detail
		WHERE mail_suppressions.reason <> 'complaint'`, strings.ToLower(email), reason, detail)
	return err
}

type sender interface {
	Send(to, subject, body string) error
}

// Mailer は、送る前に表を見て、止めた宛先なら送らない。表が読めない時は送る（確認・リセットのメールを止めない方を選ぶ）
type Mailer struct {
	Next  sender
	Store *Store
}

func (m *Mailer) Send(to, subject, body string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r, err := m.Store.Reason(ctx, to)
	if err != nil {
		slog.Warn("mail suppression の確認に失敗。送る", "err", err)
	} else if r != "" {
		return fmt.Errorf("%w（%s）", ErrSuppressed, r)
	}
	return m.Next.Send(to, subject, body)
}

// notification は、SES の知らせ（RawMessageDelivery なので本文がそのまま SES の JSON）
type notification struct {
	Type   string `json:"notificationType"`
	Bounce *struct {
		Type       string `json:"bounceType"`    // Permanent・Transient・Undetermined
		SubType    string `json:"bounceSubType"` // General・NoEmail・OnAccountSuppressionList など
		Recipients []struct {
			Email  string `json:"emailAddress"`
			Status string `json:"status"`
		} `json:"bouncedRecipients"`
	} `json:"bounce"`
	Complaint *struct {
		FeedbackType string `json:"complaintFeedbackType"`
		Recipients   []struct {
			Email string `json:"emailAddress"`
		} `json:"complainedRecipients"`
	} `json:"complaint"`
}

// Apply は、知らせ 1 件を表に入れる。Transient（受信箱がいっぱい・自動返信 など）は止めない。kind はログ用の種類
func Apply(ctx context.Context, s *Store, body []byte) (kind string, added []string, err error) {
	var n notification
	if err := json.Unmarshal(body, &n); err != nil {
		return "", nil, err
	}
	kind = n.Type
	if n.Bounce != nil {
		kind += "/" + n.Bounce.Type + "/" + n.Bounce.SubType
	}
	switch {
	case n.Type == "Bounce" && n.Bounce != nil && n.Bounce.Type == "Permanent":
		for _, r := range n.Bounce.Recipients {
			if err := s.Add(ctx, r.Email, "bounce", n.Bounce.SubType+" "+r.Status); err != nil {
				return kind, added, err
			}
			added = append(added, r.Email)
		}
	case n.Type == "Complaint" && n.Complaint != nil:
		for _, r := range n.Complaint.Recipients {
			if err := s.Add(ctx, r.Email, "complaint", n.Complaint.FeedbackType); err != nil {
				return kind, added, err
			}
			added = append(added, r.Email)
		}
	}
	return kind, added, nil
}

type Poller struct {
	SQS   *sqs.Client
	Queue string
	Store *Store
}

// Run は、ctx が切れるまで SQS を long polling で取りに行く。表に入れられた知らせだけ消す（失敗したものは見えない時間の後に戻る）
func (p *Poller) Run(ctx context.Context) {
	for ctx.Err() == nil {
		out, err := p.SQS.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{QueueUrl: &p.Queue, MaxNumberOfMessages: 10, WaitTimeSeconds: 20})
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("mail feedback の受け取りに失敗", "err", err)
				time.Sleep(5 * time.Second)
			}
			continue
		}
		for _, m := range out.Messages {
			kind, added, err := Apply(ctx, p.Store, []byte(aws.ToString(m.Body)))
			if err != nil {
				slog.Warn("mail feedback を表に入れられない", "err", err)
				continue
			}
			slog.Info("mail feedback", "kind", kind, "suppressed", added)
			if _, err := p.SQS.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: &p.Queue, ReceiptHandle: m.ReceiptHandle}); err != nil {
				slog.Warn("mail feedback を消せない", "err", err)
			}
		}
	}
}

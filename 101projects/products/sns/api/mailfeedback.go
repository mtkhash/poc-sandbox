package main

import (
	"cmp"
	"context"
	"log/slog"
	"os"

	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5/pgxpool"

	"sns-api/internal/adapter/mailfeedback"
)

// startMailFeedback は、SES の bounce と苦情の知らせを SQS から取りに行く係を起こす（day95 ステップ3）。
// MAIL_FEEDBACK_QUEUE（SQS の URL）が空なら起こさない（手元の Mailpit では知らせが来ない）。
// 資格情報は SES の SMTP と同じ IAM ユーザーのアクセスキー（sqs:ReceiveMessage・DeleteMessage だけを足す）
func startMailFeedback(ctx context.Context, pool *pgxpool.Pool) {
	q := os.Getenv("MAIL_FEEDBACK_QUEUE")
	slog.Info("mail feedback", "enabled", q != "")
	if q == "" {
		return
	}
	client := sqs.New(sqs.Options{
		Region:      cmp.Or(os.Getenv("AWS_REGION"), "ap-northeast-1"),
		Credentials: credentials.NewStaticCredentialsProvider(os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"), ""),
	})
	go (&mailfeedback.Poller{SQS: client, Queue: q, Store: &mailfeedback.Store{Pool: pool}}).Run(ctx)
}

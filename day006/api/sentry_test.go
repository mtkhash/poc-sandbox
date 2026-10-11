package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/getsentry/sentry-go"
	"github.com/jackc/pgx/v5/pgconn"
)

// 送ったイベントを記録するだけのTransport（sentry-go付属のモック）でHubを作り、contextに入れる
func newTestHub(t *testing.T) (context.Context, *sentry.MockTransport) {
	t.Helper()
	transport := &sentry.MockTransport{}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:       "https://public@example.com/1",
		Transport: transport,
	})
	if err != nil {
		t.Fatal(err)
	}
	hub := sentry.NewHub(client, sentry.NewScope())
	return sentry.SetHubOnContext(context.Background(), hub), transport
}

func TestSentryErrorHandler(t *testing.T) {
	ctx, transport := newTestHub(t)
	logger := slog.New(contextHandler{sentryErrorHandler{}})

	logger.ErrorContext(ctx, "errなしのERROR（5xxの時のリクエストのログ）", "status", 500)
	logger.WarnContext(ctx, "WARNは送らない", "err", errors.New("warn"))
	logger.ErrorContext(ctx, "送るERROR", "err", errors.New("元のエラー"), "attempts", 5) // ← この行がスタックの一番上になる

	events := transport.Events()
	if len(events) != 1 {
		t.Fatalf("送ったイベントが%d件（1件のはず）", len(events))
	}
	ev := events[0]

	if got := ev.Exception[0].Value; got != "元のエラー" {
		t.Errorf("例外のメッセージ = %q", got)
	}
	log := ev.Contexts["log"]
	if log["message"] != "送るERROR" || log["attempts"] != "5" {
		t.Errorf("logコンテキスト = %v", log)
	}

	// 一番上（最後）のフレームが、このテストの ErrorContext を呼んだ行になっている（Handlerとslogの中は捨てられている）
	frames := ev.Exception[len(ev.Exception)-1].Stacktrace.Frames
	top := frames[len(frames)-1]
	if top.Function != "TestSentryErrorHandler" {
		t.Errorf("一番上のフレーム = %s (%s:%d)", top.Function, top.AbsPath, top.Lineno)
	}
}

// DBにつなげないエラーは、どのハンドラーで起きても同じfingerprint（1件のIssue）になる
func TestSentryFingerprint(t *testing.T) {
	ctx, transport := newTestHub(t)
	logger := slog.New(sentryErrorHandler{})

	// 本物の *pgconn.ConnectError を作る（つながらない宛先に、すぐ諦める設定でつなぐ）
	_, connectErr := pgconn.Connect(ctx, "postgres://app@127.0.0.1:1/x?connect_timeout=1")
	if connectErr == nil {
		t.Fatal("接続できてしまった")
	}
	logger.ErrorContext(ctx, "一覧の取得に失敗しました", "err", fmt.Errorf("包んでも: %w", connectErr))
	logger.ErrorContext(ctx, "ほかのエラー", "err", errors.New("ほか"))

	events := transport.Events()
	if len(events) != 2 {
		t.Fatalf("送ったイベントが%d件", len(events))
	}
	if got := events[0].Fingerprint; len(got) != 1 || got[0] != "database-unavailable" {
		t.Errorf("DBにつなげないエラーのfingerprint = %v", got)
	}
	if got := events[1].Fingerprint; got != nil {
		t.Errorf("ほかのエラーのfingerprint = %v（既定のまま nil のはず）", got)
	}
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/getsentry/sentry-go"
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

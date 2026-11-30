package store

import (
	"context"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
)

// 1リクエストで流した SQL の本数を数える（day70 ステップ2）。
// リクエストの ctx に数え役を入れ、pgx のトレーサーが SQL の度に足す。resolver の ctx はリクエストの ctx から作られるので届く。

type counterKey struct{}

type Counter struct{ n atomic.Int64 }

func (c *Counter) Load() int64 { return c.n.Load() }

func WithCounter(ctx context.Context) (context.Context, *Counter) {
	c := &Counter{}
	return context.WithValue(ctx, counterKey{}, c), c
}

type CountTracer struct{}

func (CountTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if c, ok := ctx.Value(counterKey{}).(*Counter); ok {
		c.n.Add(1)
	}
	return ctx
}

func (CountTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func CounterFrom(ctx context.Context) (*Counter, bool) {
	c, ok := ctx.Value(counterKey{}).(*Counter)
	return c, ok
}

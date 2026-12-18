package graph

import (
	"context"
	"errors"
	"log/slog"

	"github.com/99designs/gqlgen/graphql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// PresentError は resolver のエラーを外に出す形にする（day70 ステップ2）。
// gqlgen の既定は err.Error() をそのまま返すので、DB のエラー文（テーブル名・制約名・SQLSTATE）が外に出た。
// DB のエラーは中身を隠してログにだけ残す（day14 の problem.go と同じ方針）。CHECK 制約の違反（23514）は入力の誤りとして返す。
func PresentError(ctx context.Context, err error) *gqlerror.Error {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return graphql.DefaultErrorPresenter(ctx, err)
	}
	ge := graphql.DefaultErrorPresenter(ctx, err)
	if pe.Code == "23514" { // check_violation: 文字数・空白だけ（スキーマに書けず、DB の CHECK 制約で止まる）
		ge.Message = "入力が決まりに合いません（文字数か、空白だけ）"
		ge.Extensions = map[string]any{"code": "BAD_USER_INPUT"}
		return ge
	}
	slog.ErrorContext(ctx, "db error", "err", err)
	ge.Message = "内部のエラー"
	ge.Extensions = map[string]any{"code": "INTERNAL"}
	return ge
}

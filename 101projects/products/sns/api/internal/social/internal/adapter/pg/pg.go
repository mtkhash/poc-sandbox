// Package pg は、core の表に対する口（ポート）を、PostgreSQL で満たす（day35）。SQL はここだけ。
// 機能ごとにファイルを分け、型も機能ごとに別（reset.go の Reset、verify.go の Verify）。決まりは持たず、1つの操作は1つの SQL。
// 時刻は、core が時計から渡す now で比べる（SQL の now() は使わない。テストで時計を動かせるように）
package pg

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

func isUnique(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

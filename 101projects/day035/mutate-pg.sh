#!/bin/sh
# adapter/pg の SQL の決まりを1つずつ壊して、本物の DB のテストが気づくか確かめる（変異テスト）。ファイルは試した後に元へ戻す
# 前提: products/sns で db が起動している。使い方: day035/mutate-pg.sh
cd "$(dirname "$0")/../products/sns/api" || exit 1
export TEST_DATABASE_URL="${TEST_DATABASE_URL:-postgres://app:app@127.0.0.1:5436/sns}"
mut() { # label file perl-expr
  cp "$2" "$2.bak"; perl -0pi -e "$3" "$2"
  if cmp -s "$2" "$2.bak"; then echo "（置き換えが当たらなかった）$1"; mv "$2.bak" "$2"; return; fi
  printf "%-56s" "$1"
  go test -count=1 ./internal/adapter/pg >/dev/null 2>&1 && echo "通る（見逃す）" || echo "落ちる（気づく）"
  mv "$2.bak" "$2"
}
mut "見える範囲: canSeeSQL を常に真に" internal/adapter/pg/visibility.go 's/const canSeeSQL = `\(NOT u.is_private OR/const canSeeSQL = `(true OR/'
mut "AI の検索から canSeeSQL を外す" internal/adapter/pg/ai.go 's/WHERE `\+canSeeSQL\+` AND p.body/WHERE true AND p.body/'
mut "リセット: 失敗しても巻き戻さない" internal/adapter/pg/reset.go 's/if err := f\(&resetTx\{ctx: ctx, tx: tx\}\); err != nil \{\n\t\treturn err\n\t\}/_ = f(&resetTx{ctx: ctx, tx: tx})/'
mut "リセット: UseReset の used_at IS NULL を外す" internal/adapter/pg/reset.go 's/AND used_at IS NULL AND expires_at > \$2 RETURNING user_id/AND expires_at > \$2 RETURNING user_id/'
mut "リフレッシュ: 行のロック（FOR UPDATE）を外す" internal/adapter/pg/account.go 's/ FOR UPDATE`, tokenHash\)/`, tokenHash)/'
mut "鍵を外した時の承認を外す" internal/adapter/pg/user.go 's/UPDATE follows SET status = .accepted. WHERE followee_id = \$1 AND status = .pending./SELECT 1/'
go test -count=1 ./internal/adapter/pg 2>&1 | tail -1

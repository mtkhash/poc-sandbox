#!/bin/sh
# 決まりを1行消して、テストが気づくか確かめる（変異テスト）。ファイルは試した後に元へ戻す
cd "$(dirname "$0")"
mut() { # file perl-expr label pkg
  cp "$1" "$1.bak"; perl -0pi -e "$2" "$1"
  printf "%-52s" "$3"
  go test -count=1 "$4" >/dev/null 2>&1 && echo "通る（見逃す）" || echo "落ちる（気づく）"
  mv "$1.bak" "$1"
}
mut hexagonal/core/reset.go 's/keys, err = tx.RevokeAPIKeys\(id, now\)/keys, err = 0, error(nil)/' "hexagonal: API キーを止める呼び出しを消す" ./hexagonal/core
mut slice/resetpw/confirm.go 's/keys, err = tx.revokeAPIKeys\(id, now\)/keys, err = 0, error(nil)/' "slice: API キーを止める呼び出しを消す" ./slice/resetpw
mut layered/repository/postgres.go 's/UPDATE api_keys SET revoked_at = \$2 WHERE user_id = \$1 AND revoked_at IS NULL/SELECT 1 WHERE \$1 = \$1 AND \$2 = \$2/' "layered: SQL の api_keys の UPDATE を消す" ./layered/...
mut hexagonal/core/reset.go 's/tx.BumpGeneration\(id\)/error(nil)/' "hexagonal: 世代を進める呼び出しを消す" ./hexagonal/core
mut layered/repository/postgres.go 's/, token_generation = token_generation \+ 1//' "layered: SQL の token_generation を消す" ./layered/...
mut layered/service/service.go 's/s.AppURL \+ "\/reset/"http:\/\/evil.test\/reset/' "layered: リンクの宛先を別サイトに固定" ./layered/...

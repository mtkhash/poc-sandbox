#!/bin/bash
# 移した後の api で、特性テスト（behavior.mjs）・リセット（reset-api.mjs）・day32 の3本を流し、ベースライン（$BASE の下）と突き合わせる。
# 使い方: BASE=<ベースラインの置き場> [AFTER=<今回の出力の置き場>] day035/compare.sh
# ベースラインを取る時（移す前）: AFTER=<置き場> day035/compare.sh   （BASE を付けない。流して出力を置くだけで、突き合わせない）
# api は docker compose のイメージを作り直す。IP ごとのメールの上限（続けて10通）があるので、スクリプトごとに api を起動し直す
set -u
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT/products/sns" || exit 1
AFTER="${AFTER:-${BASE:-/tmp}/../after}"; mkdir -p "$AFTER"
# 「リセットの宛先」の2行は、直前に送ったメールが窓（r0 以降）に入るかどうかの揺れで、元のコードでも実行ごとに変わるので外す（day35 ステップ6）
norm() { sed -E 's/[0-9]{4,}/N/g' "$1" | grep -v 'リセットの宛先'; }
fresh() { PWNED_PASSWORDS_URL=off docker compose up -d --build api >/dev/null 2>&1; sleep 4; }
ok=1
"$ROOT/day035/run-behavior.sh" "$AFTER/behavior.txt"
fresh; node "$ROOT/day035/reset-api.mjs" > "$AFTER/reset-api.txt" 2>&1
for f in holes edges change-email; do
  PWNED_PASSWORDS_URL=off docker compose restart api >/dev/null 2>&1; sleep 3
  (cd "$ROOT/day032" && node $f.mjs > "$AFTER/$f.txt" 2>&1)
done
if [ -z "${BASE:-}" ]; then echo "ベースラインを $AFTER に置いた"; exit 0; fi
for f in behavior reset-api holes edges change-email; do
  if diff <(norm "$BASE/$f.txt") <(norm "$AFTER/$f.txt") >/dev/null 2>&1; then echo "$f: 同じ"; else echo "$f: 違う"; diff <(norm "$BASE/$f.txt") <(norm "$AFTER/$f.txt") | head -20; ok=0; fi
done
echo "api の ERROR ログ: $(docker logs sns-api-1 2>&1 | grep -c '"level":"ERROR"')"
[ $ok = 1 ]

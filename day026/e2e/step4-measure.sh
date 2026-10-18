#!/bin/bash
# day25 ステップ4: /lab/timeline を、やり方ごとに N 回呼び、BFF の中で測った時間の中央値と Go を呼んだ回数を出す
# 前提: LAB=1 で web を起動。往復の遅れは LAB_DELAY で api に入れる
cd "$(dirname "$0")/.."
N=${N:-20}
OUT=$(node e2e/make-session.mjs carol 3600)
SID=$(printf '%s\n' "$OUT" | sed -n 1p)
docker compose exec -T db psql -U bff -d bff -Atc "$(printf '%s\n' "$OUT" | sed -n 2p)" >/dev/null
for mode in joined serial parallel dedup batch; do
  curl -s -H "cookie: sid=$SID" "localhost:8100/lab/timeline?mode=$mode" >/dev/null # 1回目（接続を作る）は数えない
  R=$(for i in $(seq $N); do curl -s -H "cookie: sid=$SID" "localhost:8100/lab/timeline?mode=$mode"; echo; done)
  MED=$(printf '%s\n' "$R" | jq -s 'map(.ms) | sort | .[length/2|floor]')
  printf '%s\n' "$R" | tail -1 | jq -c --argjson med "$MED" '{mode, median_ms: $med, calls, items, authors, withLikes, degraded}'
done

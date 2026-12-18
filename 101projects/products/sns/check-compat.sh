#!/bin/sh
# 外向けの仕様（v1・v2）が、比べる元（既定は origin/main）から互換を壊していないかを oasdiff で確かめる（day27 ステップ4）。
# 外の人のコードは直せないので、出した版は互換を壊さない。壊す変更は、次の版（v3）として足す
#   ./check-compat.sh [比べる元の ref]
set -e
cd "$(dirname "$0")"
base=${1:-origin/main}
oasdiff() { go run github.com/oasdiff/oasdiff@v1.33.0 "$@"; }
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
for v in v1 v2; do
  if ! git show "$base:products/sns/api/oapi/$v.yaml" > "$tmp/$v.yaml" 2>/dev/null; then
    echo "$v: $base にまだない（新しい版）"; continue
  fi
  oasdiff breaking "$tmp/$v.yaml" "api/oapi/$v.yaml" --fail-on ERR
  echo "$v: $base から互換を壊していません"
done

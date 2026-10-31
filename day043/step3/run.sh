#!/bin/bash
# ステップ3を、synchronous_commit（local・on）× replica のつなぎ先（primary・ha）× 回数 で回す。$2 は -partition の時間（例: 1s）
cd "$(dirname "$0")/.."
for mode in local on; do
  for up in primary ha; do
    for i in $(seq "${1:-3}"); do
      docker compose down -v >/dev/null 2>&1
      REPLICA_UPSTREAM=$up docker compose up -d --wait >/dev/null 2>&1 || { echo "up に失敗"; exit 1; }
      go run ./step3 -mode $mode -upstream $up -partition "${2:-0}"
      echo
    done
  done
done

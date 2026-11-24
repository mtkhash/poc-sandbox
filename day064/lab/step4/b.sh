#!/bin/bash
# day64 ステップ4 B: TOKEN_GEN_TTL=5s で api・api2 を作り直し、b.mjs を5回（メールの上限を避けて20秒ずつ空ける）
cd "$(dirname "$0")"; . ./env4.sh
export TOKEN_GEN_TTL=5s TOKEN_GEN_STALE=0
(cd ../../../products/sns && docker compose up -d --wait --no-build api api2 >/dev/null 2>&1)
for i in 1 2 3 4 5; do
  node b.mjs $i
  sleep 20
done

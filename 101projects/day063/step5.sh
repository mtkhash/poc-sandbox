#!/usr/bin/env bash
# day63 ステップ5: キャンセル。pgx・go-sql-driver に 200ms の期限、HTTP の客が 200ms で切る（r.Context() を渡す・渡さない）
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day63-pg-1 alpine:3 /probe cancel)
for i in 1 2 3; do
  echo "--- $i"
  for k in pg mysql http-ctx http-noctx; do printf '%-10s: %s\n' $k "$("${P[@]}" $k)"; done
done

#!/usr/bin/env bash
# day63 ステップ2: プールの上限 10 で同時 100 本（期限なし・200ms）、上限なしで同時 150 本（max_connections=100）
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day63-pg-1 alpine:3 /probe limit)
for i in 1 2 3; do
  echo "--- $i"
  echo "上限10・100本        : $("${P[@]}" 10 100 0)"
  echo "上限10・100本・200ms : $("${P[@]}" 10 100 200)"
  echo "上限なし・150本      : $("${P[@]}" 0 150 0)"
done

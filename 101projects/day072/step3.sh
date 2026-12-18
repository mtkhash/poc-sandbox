#!/bin/sh
# ステップ3: 方式 A〜D ごとに店を起動し直し、同じ checkout.session.completed を10通（同時・順に）送る
# 先に店を LAB_CAPTURE=1 で動かして本物を1通記録しておく（logs/captured-checkout.session.completed.json）
set -a; . ./.env; set +a
export STRIPE_WEBHOOK_SECRET="$(stripe listen --print-secret 2>/dev/null)"   # CLI の今の秘密（ログインし直すと変わる）
cd shop && go build -o /tmp/day72shop . || exit 1
for mode in A B C D; do
  pkill -f /tmp/day72shop; sleep 0.5
  WEBHOOK_MODE=$mode /tmp/day72shop > ../logs/shop-$mode.log 2>&1 &
  sleep 1
  for run in 1 2 3; do printf '%s 同時 %s: ' $mode $run; go run ./cmd/step3 -n 10; done
  printf '%s 順   1: ' $mode; go run ./cmd/step3 -n 10 -seq
done
pkill -f /tmp/day72shop
# 同じ注文についての、ID の違う10通（C と D）
for mode in C D; do
  WEBHOOK_MODE=$mode /tmp/day72shop > ../logs/shop-$mode.log 2>&1 &
  sleep 1
  printf '%s 別ID 同時: ' $mode; go run ./cmd/step3 -n 10 -newid
  pkill -f /tmp/day72shop; sleep 0.5
done

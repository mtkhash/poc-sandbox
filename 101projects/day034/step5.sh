#!/bin/sh
# ステップ5: 1台を止めた時にもう1台が受けるか。lb の設定（lb-variants/*.conf）× 止め方（kill = 突然落ちて IP ごと消える、pause = 受け付けるが返事がない）× 種類（get・post）。
# 検証用の nginx（lbtest、8104）を同じネットワークに立てて測る。compose の lb（8103）は触らない。
# 各回: 25 秒、毎秒 40 リクエスト。5 秒目に api2 を止め、最後に戻す
# CT=12000 のようにすると、クライアントの待ち（既定 5000 ms）を替えられる
# 使い方: sh step5.sh [variant] [kill|pause] [get|post]   （引数なしなら全部。products/sns で docker compose --profile lb up -d が済んでいること）
cd "$(dirname "$0")" || exit 1
D=$(pwd)
C="docker compose --project-directory ../products/sns --profile lb"
VARIANTS=${1:-"v0-default v1-timeouts v2-retry"}; FAULTS=${2:-"kill pause"}; KINDS=${3:-"get post"}

for v in $VARIANTS; do
  for f in $FAULTS; do
    for k in $KINDS; do
      docker rm -f lbtest >/dev/null 2>&1
      docker run -d --rm --name lbtest --network sns_default -v "$D/lb-variants/$v.conf:/etc/nginx/conf.d/default.conf:ro" -p 127.0.0.1:8104:8080 nginx:1.29-alpine >/dev/null
      sleep 1
      (sleep 5; case $f in kill) $C kill api2 >/dev/null 2>&1;; pause) $C pause api2 >/dev/null 2>&1;; esac) &
      printf "%-14s %-5s %-4s " "$v" "$f" "$k"
      node failover.mjs --url http://127.0.0.1:8104 --kind $k --rps 40 --secs 25 --client-timeout ${CT:-5000}
      wait
      case $f in kill) $C start api2 >/dev/null 2>&1;; pause) $C unpause api2 >/dev/null 2>&1;; esac
      until curl -s -o /dev/null "http://127.0.0.1:8102/v2/me"; do sleep 0.3; done
      docker rm -f lbtest >/dev/null 2>&1
    done
  done
done

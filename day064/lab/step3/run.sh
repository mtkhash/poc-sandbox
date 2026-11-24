#!/bin/sh
# day64 ステップ3: 検証用の LB（nginx-v1・haproxy-a・haproxy-b）× 止め方（kill・pause）× 種類（get・post）。day034/step5.sh と同じ形
# 25 秒・毎秒 40 件、5 秒目に api2 を止め、最後に戻す。CT でクライアントの諦め（既定 5000ms）。LB のログは logs3/ に残す
# 使い方: sh run.sh <回> [lbs] [faults] [kinds]
cd "$(dirname "$0")" || exit 1
D=$(pwd); R=${1:-1}
C="docker compose --project-directory ../../../products/sns --profile lb"
LBS=${2:-"nginx-v1 haproxy-a haproxy-b"}; FAULTS=${3:-"kill pause"}; KINDS=${4:-"get post"}
mkdir -p logs3
for lb in $LBS; do for f in $FAULTS; do for k in $KINDS; do
  docker rm -f lbtest >/dev/null 2>&1
  case $lb in
    nginx-*) docker run -d --name lbtest --network sns_default -v "$D/$lb.conf:/etc/nginx/conf.d/default.conf:ro" -p 127.0.0.1:8104:8080 nginx:1.29-alpine >/dev/null ;;
    haproxy-*) docker run -d --name lbtest --network sns_default -v "$D/$lb.cfg:/usr/local/etc/haproxy/haproxy.cfg:ro" -p 127.0.0.1:8104:8080 haproxy:lts-alpine >/dev/null ;;
  esac
  sleep 3
  (sleep 5; python3 -c 'import time;print(time.time())' > "logs3/$R-$lb-$f-$k-ct${CT:-5000}.stop"; case $f in kill) $C kill api2 >/dev/null 2>&1;; pause) docker pause sns-api2-1 >/dev/null 2>&1;; esac) &
  printf "%s %-10s %-5s %-4s ct=%s " "$R" "$lb" "$f" "$k" "${CT:-5000}"
  node fo.mjs --url http://127.0.0.1:8104 --kind $k --rps 40 --secs 25 --client-timeout ${CT:-5000}
  wait
  python3 -c 'import time;print(time.time())' > "logs3/$R-$lb-$f-$k-ct${CT:-5000}.back"
  case $f in kill) $C start api2 >/dev/null 2>&1;; pause) docker unpause sns-api2-1 >/dev/null 2>&1;; esac
  until curl -s -o /dev/null "http://127.0.0.1:8102/readyz"; do sleep 0.3; done
  sleep 6   # HAProxy が UP に戻すのをログに残す
  docker logs -t lbtest > "logs3/$R-$lb-$f-$k-ct${CT:-5000}.log" 2>&1
  docker rm -f lbtest >/dev/null 2>&1
done; done; done

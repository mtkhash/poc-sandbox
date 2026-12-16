#!/usr/bin/env bash
# day90 ステップ1: 段ごとに k6 を流し、その間の CPU（docker stats、負荷の中ほどの3回の平均）を添える
#   bash step1.sh open "10 35 50 70 100" cookies.txt   /   bash step1.sh closed "1 5 20" cookies.txt
set -eu
cd "$(dirname "$0")"
MODE=$1
COOKIE_FILE=$3   # cookie.mjs（day57）の出力を1行に1人分並べたもの
for n in $2; do
  k6 run -q -e MODE="$MODE" -e RATE="$n" -e VUS="$n" -e COOKIES="$COOKIE_FILE" step1.js > /tmp/day90-k6.json 2>/tmp/day90-k6.err &
  pid=$!
  sleep 6
  for _ in 1 2 3; do docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}}' sns-web-1 sns-api-1 sns-db-1 sns-edge-1; done |
    awk '{sub("%","",$2); c[$1]+=$2; m[$1]=$3} END{for(k in c) printf "%s=%.0f%%/%s ", k, c[k]/3, m[k]; print ""}' > /tmp/day90-cpu.txt
  wait $pid || cat /tmp/day90-k6.err
  echo "$(cat /tmp/day90-k6.json) $(cat /tmp/day90-cpu.txt)"
  sleep 3
done

#!/bin/bash
# day64 ステップ2: 二重にした構成（env2.sh）で部品を1つずつ kill し、40 秒の間 check.mjs を繰り返す。戻してもう一度流す
#   ./step2.sh <ラベルの前置き> <部品...> >> out2b.jsonl   各行に t（kill からの秒）を足す。区間の時刻は windows.txt
cd "$(dirname "$0")"
. ./env2.sh
SNS=../../products/sns
pre=$1; shift
for rep in 1 2; do
  for c in "$@"; do
    L="$pre$c-$rep"
    since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    (cd $SNS && docker compose kill "$c" >/dev/null 2>&1)
    t0=$(date +%s)
    while [ $(( $(date +%s) - t0 )) -lt 40 ]; do
      t=$(( $(date +%s) - t0 ))
      node check.mjs "$L" | sed "s/^{/{\"t\":$t,/"
    done
    until=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    echo "$L $since $until" >> windows.txt
    mkdir -p logs2; for s in edge lb api api2 web web2; do docker logs --timestamps --since "$since" sns-$s-1 > logs2/$L.$s.log 2>&1; done
    u0=$(date +%s)
    (cd $SNS && docker compose up -d --wait --no-build >/dev/null 2>&1)
    echo "{\"label\":\"$L\",\"op\":\"up\",\"sec\":$(( $(date +%s) - u0 ))}"
    node check.mjs "$L-back"
  done
done

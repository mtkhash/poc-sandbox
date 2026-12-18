#!/bin/bash
# day57 ステップ4: ログインだけ（A）と、タイムラインに混ぜる（B）を段ごとに流し、その間 docker stats・k6 の CPU を取る。B のログイン 100 回の段で pprof（CPU・trace）も撮る。結果は OUT（既定 ./out4）に
#   bash step4.sh
set -u
cd "$(dirname "$0")"
OUT=${OUT:-out4}; mkdir -p "$OUT"; : > "$OUT/results.ndjson"; : > "$OUT/stats.tsv"
run() { # $1=ラベル、$2=pprof を撮るか、残りは k6 の -e
  local label=$1 prof=$2; shift 2
  ( sleep 6; for i in 1 2 3 4 5 6; do
      docker stats --no-stream --format "{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}" sns-api-1 sns-db-1 | sed "s/^/$label\t/" >> "$OUT/stats.tsv"
      ps -Ao pcpu,comm | awk -v l="$label" '$2 ~ /k6$/ {print l"\tk6\t"$1"%"}' >> "$OUT/stats.tsv"
      sleep 1
    done ) &
  local mon=$!
  if [ "$prof" = 1 ]; then
    ( sleep 6; curl -so "$OUT/cpu-$label.pb.gz" 'http://127.0.0.1:6060/debug/pprof/profile?seconds=10'
      curl -so "$OUT/trace-$label.out" 'http://127.0.0.1:6060/debug/pprof/trace?seconds=2' ) &
  fi
  k6 run -q "$@" step4.js 2>>"$OUT/k6.err" | tail -1 | sed "s/^{/{\"label\":\"$label\",/" >> "$OUT/results.ndjson"
  wait
  sleep 5
}
for r in ${LOGIN_ONLY:-25 50 75 100 125 150}; do run "login-$r" 0 -e LOGIN_RATE=$r -e TL_RATE=0; done
for r in ${MIXED:-0 25 50 100 150}; do run "mixed-$r" $([ "$r" = 100 ] && echo 1 || echo 0) -e LOGIN_RATE=$r -e TL_RATE=1000; done

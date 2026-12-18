#!/bin/bash
# day57 ステップ2: 段ごとに k6 を流し、その間 docker stats・k6 の CPU・sns_social の接続の状態を取る。結果は OUT（既定 ./out2）に
#   bash step2.sh
set -u
cd "$(dirname "$0")"
OUT=${OUT:-out2}; mkdir -p "$OUT"; : > "$OUT/results.ndjson"; : > "$OUT/stats.tsv"; : > "$OUT/pg.tsv"
SNS=../../products/sns
run() { # $1=ラベル、残りは k6 の -e
  local label=$1; shift
  ( sleep 5; for i in 1 2 3 4 5 6; do
      docker stats --no-stream --format "{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}" sns-api-1 sns-db-1 sns-web-1 sns-edge-1 | sed "s/^/$label\t/" >> "$OUT/stats.tsv"
      ps -Ao pcpu,comm | awk -v l="$label" '$2 ~ /k6$/ {print l"\tk6\t"$1"%"}' >> "$OUT/stats.tsv"
      (cd $SNS && docker compose exec -T db psql -U app -d sns -Atc "SELECT state, count(*) FROM pg_stat_activity WHERE usename='sns_social' GROUP BY state ORDER BY 1") | sed "s/^/$label\t/" >> "$OUT/pg.tsv"
      sleep 1
    done ) &
  local mon=$!
  k6 run -q "$@" step2.js 2>>"$OUT/k6.err" | tail -1 | sed "s/^{/{\"label\":\"$label\",/" >> "$OUT/results.ndjson"
  wait $mon
  sleep 3
}
for v in 1 5 10 20 50 100 200; do run "closed-$v" -e MODE=closed -e VUS=$v; done
for r in ${RATES:-500 1000 2000 3000 4000 6000}; do run "open-$r" -e MODE=open -e RATE=$r; done

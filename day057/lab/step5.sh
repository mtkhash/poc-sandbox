#!/usr/bin/env bash
# day57 ステップ5: argon2id に移した後のログインの負荷。api を LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 で上げておく
#   bash step5.sh migrate         load0001〜load2000 を1回ずつログインさせて作り直す（8 VU）
#   bash step5.sh open "50 100"   開いたモデルの段ごとに、k6 と docker stats（1 秒ごと）
#   bash step5.sh flood 200       1 回だけ。api のメモリが LIMIT_MIB（既定 2560）を超えたら k6 を止める
# 記録は out5/（results.ndjson・stats-<段>.tsv）
set -u
cd "$(dirname "$0")"
OUT=${OUT:-out5}
mkdir -p "$OUT"
LIMIT_MIB=${LIMIT_MIB:-2560}

# sampler は、api・db の CPU とメモリを 1 秒ごとに書く（MiB に直す）。$1 = 記録の名前
sampler() {
  local f="$OUT/stats-$1.tsv"
  : >"$f"
  docker stats --format '{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}' sns-api-1 sns-db-1 2>/dev/null | python3 -u stats.py >>"$f"
}
# stop_sample は、裏の docker stats を止める（関数の subshell を kill しても、パイプの先は残るため）
stop_sample() { pkill -f "docker stats --format {{.Name}}" 2>/dev/null; wait "$1" 2>/dev/null; }

run() { # $1 = 段の名前、残りは k6 の引数
  local tag=$1; shift
  sampler "$tag" & local sp=$!
  k6 run -q "$@" step5.js 2>>"$OUT/k6.err" | sed "s/^{/{\"tag\":\"$tag\",/" | tee -a "$OUT/results.ndjson"
  stop_sample $sp
}

case "${1:-}" in
migrate) run migrate -e MODE=all -e VUS=${VUS:-8} ;;
open) for r in ${2:-50 100 125 150 175}; do run "open-$r" -e MODE=open -e RATE="$r"; sleep 5; done ;;
flood)
  r=${2:-200}
  sampler "flood-$r" & sp=$!
  k6 run -q -e MODE=open -e RATE="$r" step5.js 2>>"$OUT/k6.err" >"$OUT/flood-$r.json" & kp=$!
  # 安全装置: api のメモリが LIMIT_MIB を超えたら k6 を止める
  while kill -0 $kp 2>/dev/null; do
    m=$(awk -F'\t' '$2=="sns-api-1"{m=$4} END{print int(m)}' "$OUT/stats-flood-$r.tsv")
    if [ "${m:-0}" -gt "$LIMIT_MIB" ]; then echo "api ${m}MiB > ${LIMIT_MIB}MiB: k6 を止める" | tee -a "$OUT/flood-$r.log"; kill -INT $kp; sleep 2; kill $kp 2>/dev/null; break; fi
    sleep 0.5
  done
  wait $kp 2>/dev/null
  sleep 5; stop_sample $sp
  sed "s/^{/{\"tag\":\"flood-$r\",/" "$OUT/flood-$r.json" | tee -a "$OUT/results.ndjson"
  ;;
*) echo "usage: $0 migrate|open|flood" >&2; exit 2 ;;
esac

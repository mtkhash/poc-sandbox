#!/usr/bin/env bash
# day57 ステップ6: 同時のハッシュを絞る前後で、ログインの負荷を測る。api を LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 で上げておく
#   bash step6.sh login <名前> [毎秒]      ログインだけ（既定 200 回/秒、20 秒）。PROBE="5 12" で、その秒に goroutine・TCP を撮る（LAB_PPROF=1 の時）
#   bash step6.sh mixed <名前> [毎秒]      タイムライン 1,000 回/秒 ＋ ログイン（step4.js）
# 記録は out6/（results.ndjson・stats-<名前>.tsv・g<秒>-<名前>.txt など）。api のメモリが LIMIT_MIB（既定 2560）を超えたら k6 を止める
set -u
cd "$(dirname "$0")"
OUT=${OUT:-out6}
mkdir -p "$OUT"
LIMIT_MIB=${LIMIT_MIB:-2560}
PROBE=${PROBE:-}

sampler() {
  local f="$OUT/stats-$1.tsv"
  : >"$f"
  docker stats --format '{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}' sns-api-1 sns-db-1 2>/dev/null | python3 -u stats.py >>"$f"
}
stop_sample() { pkill -f "docker stats --format {{.Name}}" 2>/dev/null; wait "$1" 2>/dev/null; }

# probe は、始まって $2 秒の時に、goroutine（debug=1・2）、api の 8080 の TCP の状態ごとの数（01 = ESTABLISHED、08 = CLOSE_WAIT）を撮る
probe() {
  local tag=$1 t=$2
  sleep "$t"
  echo "probe $t $(python3 -c 'import time;print(round(time.time()-'"$T0"',1))')" >>"$OUT/$tag.log"
  curl -s "http://127.0.0.1:6060/debug/pprof/goroutine?debug=1" >"$OUT/g$t-$tag.txt"
  curl -s "http://127.0.0.1:6060/debug/pprof/goroutine?debug=2" >"$OUT/g2-$t-$tag.txt"
  docker run --rm --net container:sns-api-1 --entrypoint sh redis:7.2-alpine -c \
    "awk 'NR>1 && \$2 ~ /:1F90\$/ {c[\$4]++} END{for(k in c) print k, c[k]}' /proc/net/tcp /proc/net/tcp6" >"$OUT/tcp$t-$tag.txt" 2>&1
}

# run は、$2 の k6 の台本を流しながら、docker stats・安全装置・probe を回す。残りは k6 の引数
run() {
  local tag=$1 script=$2; shift 2
  T0=$(python3 -c 'import time;print(time.time())')
  sampler "$tag" & local sp=$!
  k6 run -q "$@" "$script" 2>>"$OUT/k6.err" >"$OUT/$tag.json" & local kp=$!
  local pp=()
  for t in $PROBE; do probe "$tag" "$t" & pp+=($!); done
  while kill -0 $kp 2>/dev/null; do
    m=$(awk -F'\t' '$2=="sns-api-1"{m=$4} END{print int(m)}' "$OUT/stats-$tag.tsv")
    if [ "${m:-0}" -gt "$LIMIT_MIB" ]; then echo "api ${m}MiB > ${LIMIT_MIB}MiB: k6 を止める $(python3 -c 'import time;print(round(time.time()-'"$T0"',1))')" | tee -a "$OUT/$tag.log"; kill -INT $kp; sleep 2; kill $kp 2>/dev/null; break; fi
    sleep 0.5
  done
  wait $kp 2>/dev/null
  for p in ${pp[@]+"${pp[@]}"}; do wait "$p" 2>/dev/null; done
  sleep ${AFTER:-5}; stop_sample $sp
  sed "s/^{/{\"tag\":\"$tag\",/" "$OUT/$tag.json" | tee -a "$OUT/results.ndjson"
}

case "${1:-}" in
login) run "$2" step6.js -e MODE=open -e RATE="${3:-200}" ;;
mixed) run "$2" step6.js -e MODE=mixed -e RATE="${3:-200}" -e TL_RATE=1000 ;;
*) echo "usage: $0 login|mixed <名前> [毎秒]" >&2; exit 2 ;;
esac

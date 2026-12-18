#!/usr/bin/env bash
# day57 ステップ6: 札の本数・メモリの上限を替えて、api を作り直してから step6.sh を流す。全部で 10 分ほど
#   bash step6-all.sh            全部
# 記録は out6/（results.ndjson に加えて、inspect-<名前>.txt に OOMKilled・RestartCount・ログの要点）
set -u
cd "$(dirname "$0")"
OUT=${OUT:-out6}
mkdir -p "$OUT"
SNS=../../products/sns

# up は、引数の環境変数で api を作り直す（メモリを空から始める）。ログインの上限は緩め、pprof を開く
up() {
  (cd "$SNS" && env "$@" LAB_PPROF=1 LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 \
    docker compose --profile web up -d --force-recreate api >/dev/null 2>&1)
  for _ in $(seq 30); do [ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8101/timeline)" != 000 ] && break; sleep 1; done
  sleep 2
}

# after は、落ちたか・再起動の回数・メモリを残す
after() {
  local tag=$1
  {
    docker inspect sns-api-1 --format 'OOMKilled={{.State.OOMKilled}} RestartCount={{.RestartCount}} Status={{.State.Status}} StartedAt={{.State.StartedAt}} FinishedAt={{.State.FinishedAt}} ExitCode={{.State.ExitCode}}'
    docker stats --no-stream --format 'mem={{.MemUsage}}' sns-api-1
    docker logs --since 2m sns-api-1 2>&1 | grep -ciE 'busy' | sed 's/^/busy のログ: /'
    docker logs --since 2m sns-api-1 2>&1 | grep -iE 'panic|killed|out of memory|fatal' | head -3
  } >"$OUT/inspect-$tag.txt"
}

one() {
  local tag=$1 kind=$2; shift 2
  up "$@"
  bash step6.sh "$kind" "$tag" 200 >/dev/null
  after "$tag"
  sleep 3
}

case "${1:-all}" in
all)
  one c1-nosem login PASSWORD_HASH_CONCURRENCY=1000
  one c1-n4 login PASSWORD_HASH_CONCURRENCY=4
  PROBE="5 10" one c5-n4 login PASSWORD_HASH_CONCURRENCY=4 # goroutine をもう一度（C5）
  one c1-n8 login PASSWORD_HASH_CONCURRENCY=8
  one c2-nosem-512m login PASSWORD_HASH_CONCURRENCY=1000 API_MEM_LIMIT=512m
  one c2-n4-512m login PASSWORD_HASH_CONCURRENCY=4 API_MEM_LIMIT=512m
  one c3-nosem mixed PASSWORD_HASH_CONCURRENCY=1000
  one c3-n4 mixed PASSWORD_HASH_CONCURRENCY=4
  AFTER=12 one c4-n4-gomem login PASSWORD_HASH_CONCURRENCY=4 API_GOMEMLIMIT=256MiB
  AFTER=12 one c4-n4 login PASSWORD_HASH_CONCURRENCY=4 # 比べる相手（GOMEMLIMIT なしで、止めた後のメモリ）
  ;;
redo) # 記録が欠けた回だけ流し直す
  one c1-nosem login PASSWORD_HASH_CONCURRENCY=1000
  one c1-n8 login PASSWORD_HASH_CONCURRENCY=8
  one c3-nosem mixed PASSWORD_HASH_CONCURRENCY=1000
  ;;
*) echo "usage: $0 [all|redo]" >&2; exit 2 ;;
esac

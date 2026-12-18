#!/usr/bin/env bash
# day60 ステップ3 B の速さ: GET /timeline（Go に直、開いたモデル 500 回/秒、day57 の step2.js）を、
#   plain = 暗号化なし（DATA_KEK を空。load の人は平文の列のまま）
#   nocache = 暗号化・鍵を覚えない（DATA_KEY_CACHE=0）
#   cache = 暗号化・鍵を 30 秒覚える
# で2回ずつ。load の人の行を暗号の列に移して（cmd/datakey backfill）2つの暗号化を測り、平文に戻して（plain）から plain を測る。keys・sns の DB のトランザクションの数の差も取る
#   bash step3perf.sh
set -u
cd "$(dirname "$0")"
UP=${UP:?up.sh の場所}   # ステップ1と同じ起動（scratchpad の up.sh）
DC="docker compose -f ../../products/sns/compose.yaml"
sql() { $DC exec -T db psql -U app -d "${2:-sns}" -At -c "$1"; }
xacts() { sql "SELECT datname, xact_commit + xact_rollback FROM pg_stat_database WHERE datname IN ('sns', 'keys') ORDER BY 1" postgres | tr '\n' ' '; }
RATE=${RATE:-500}
mkdir -p out3
run() {
  local mode=$1
  for k in 1 2; do
    local a b
    a=$(xacts)
    k6 run -q -e MODE=open -e RATE=$RATE ../../day057/lab/step2.js 2>/dev/null | tail -1 > out3/perf-$mode-$k.json
    b=$(xacts)
    echo "$mode $k $(cat out3/perf-$mode-$k.json) xacts_before=[$a] xacts_after=[$b]" | tee -a out3/perf.txt
  done
}
# ログインの回数のバケツは Redis にあり、前の上限（20）で使い切った残りは、上限を上げても1秒に 0.1 ずつしか戻らない（429 で止まった）。起こすたびに消す
start() {
  LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 "$@" bash "$UP" api > /dev/null 2>&1
  $DC exec -T redis sh -c "redis-cli --scan --pattern 'rl:login:*' | xargs -r redis-cli del" > /dev/null
}

: > out3/perf.txt
# トレースは切る（day57 と同じ既定の parentbased_always_off）。1,000 回/秒・全部記録では、暗号化なしでも頭打ちになった（out3/perf-1000-tracing.txt）
export API_TRACES_SAMPLER=parentbased_always_off
start env DATA_KEK= ; run plain
(cd ../../products/sns/api && go run ./cmd/datakey backfill -match '^load[0-9]{4}$') | tee -a out3/perf.txt
start env DATA_KEY_CACHE=0 ; run nocache
start env DATA_KEY_CACHE=30s ; run cache

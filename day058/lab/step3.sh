#!/bin/bash
# day58 ステップ3: replica を 100ms 遅らせ、ほかの人の読み取り（毎秒 200 回）を流しながら、書く人が「投稿 → タイムライン」を回す。
# 対策ごとに、書いた人に見えない割合・POST と GET の速さ・primary と replica の取引の数（xact_commit の差）
#   bash step3.sh [対策…]   対策 = primary | none | sticky | lsn | remote_apply
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
mkdir -p out3
PSQL="docker compose -f $SNS/compose.yaml exec -T"
REPLICA=postgres://sns_social:sns_social@db-replica:5432/sns
# posts を読んだ回数（ログインの確かめは users だけを読むので入らない）
xacts() { $PSQL $1 psql -U app -d sns -Atc "select seq_scan + coalesce(idx_scan, 0) from pg_stat_user_tables where relname = 'posts'"; }
export ANTHROPIC_API_KEY= LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000
(cd $SNS && REPLICA_ARGS="-c recovery_min_apply_delay=100ms" docker compose --profile replica up -d --wait --force-recreate db-replica >/dev/null 2>&1)
for mode in ${@:-primary none sticky lsn remote_apply}; do
  read=$REPLICA; raw=""; n=500; every=20ms
  case $mode in
    primary) read="" ;;
    sticky|lsn) raw=$mode ;;
    remote_apply)
      n=100; every=120ms
      $PSQL db psql -U app -d sns -qc "ALTER SYSTEM SET synchronous_standby_names = 'replica1'" -c "ALTER ROLE sns_social SET synchronous_commit = remote_apply" -c "select pg_reload_conf()" >/dev/null ;;
  esac
  (cd $SNS && DATABASE_URL_SOCIAL_READ=$read READ_AFTER_WRITE=$raw docker compose up -d --build --wait --force-recreate api >/dev/null 2>&1)
  k6 run -q -e DURATION=600s step3-readers.js > out3/readers-$mode.txt 2>&1 &
  k6pid=$!
  sleep 15   # 50 人のログインと、読み取りが落ち着くまで
  p0=$(xacts db); r0=$(xacts db-replica); t0=$(date +%s)
  go run ./step2 -n $n -every $every -label "$mode" | tee -a out3/result.txt
  p1=$(xacts db); r1=$(xacts db-replica); t1=$(date +%s)
  kill -INT $k6pid; wait $k6pid || true
  echo "$mode 秒=$((t1-t0)) primary で posts を読んだ=$((p1-p0)) replica で=$((r1-r0))" | tee -a out3/result.txt
  if [ $mode = remote_apply ]; then
    $PSQL db psql -U app -d sns -qc "ALTER SYSTEM RESET synchronous_standby_names" -c "ALTER ROLE sns_social RESET synchronous_commit" -c "select pg_reload_conf()" >/dev/null
  fi
done
(cd $SNS && docker compose --profile replica up -d --wait --force-recreate db-replica >/dev/null 2>&1)
(cd $SNS && DATABASE_URL_SOCIAL_READ=$REPLICA docker compose up -d --wait --force-recreate api >/dev/null 2>&1)
$PSQL db psql -U app -d sns -Atc "delete from posts where body like 'day58 step2 %'"

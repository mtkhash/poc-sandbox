#!/bin/bash
# day58 ステップ5: replica を 10 秒目に壊し、25 秒目に戻す。壊し方 = stop | pause | lag（当てるのを 30 秒遅らせる）
#   bash step5.sh <ラベル> [壊し方…]   api は replica で読む設定・判定なしで作り直す（READ_* は呼ぶ側の環境変数のまま渡す）
set -u
cd "$(dirname "$0")"
SNS=../../products/sns
mkdir -p out5
label=$1; shift
export ANTHROPIC_API_KEY= LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 DATABASE_URL_SOCIAL_READ=postgres://sns_social:sns_social@db-replica:5432/sns
R="docker compose -f $SNS/compose.yaml exec -T db-replica psql -U app -d sns -q"
for how in ${@:-stop pause lag}; do
  (cd $SNS && docker compose --profile replica up -d --wait db-replica >/dev/null 2>&1 && docker compose up -d --build --wait --force-recreate api >/dev/null 2>&1)
  go run ./step5 -label "$label $how" > out5/tmp.txt &
  pid=$!
  sleep 13   # ログイン（52 人）の分の 3 秒 ＋ 10 秒
  case $how in
    stop) docker stop sns-db-replica-1 >/dev/null ;;
    pause) docker pause sns-db-replica-1 >/dev/null ;;
    lag) $R -c "ALTER SYSTEM SET recovery_min_apply_delay = '30s'" -c "SELECT pg_reload_conf()" >/dev/null ;;
  esac
  sleep 15
  case $how in
    stop) docker start sns-db-replica-1 >/dev/null ;;
    pause) docker unpause sns-db-replica-1 >/dev/null ;;
    lag) $R -c "ALTER SYSTEM RESET recovery_min_apply_delay" -c "SELECT pg_reload_conf()" >/dev/null ;;
  esac
  wait $pid
  docker compose -f $SNS/compose.yaml logs api 2>&1 | grep -E '"level":"(WARN|ERROR)"' > "out5/api-$label-$how.log" || true
  tee -a out5/result.txt < out5/tmp.txt
done
rm -f out5/tmp.txt
docker compose -f $SNS/compose.yaml exec -T db psql -U app -d sns -Atc "delete from posts where body like 'day58 step5 %'"

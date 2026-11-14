#!/bin/bash
# day58 ステップ2: replica で読む api に、Go に直（500 回）と画面（50 回）。replica の遅らせ方（0・100ms）ごとに2回ずつ
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
mkdir -p out2
export DATABASE_URL_SOCIAL_READ=postgres://sns_social:sns_social@db-replica:5432/sns ANTHROPIC_API_KEY=
(cd $SNS && docker compose --profile web up -d --build --wait api web edge >/dev/null 2>&1)
for delay in 0 100ms; do
  args=""; [ $delay != 0 ] && args="-c recovery_min_apply_delay=$delay"
  (cd $SNS && REPLICA_ARGS="$args" docker compose --profile replica up -d --wait --force-recreate db-replica >/dev/null 2>&1)
  docker compose -f $SNS/compose.yaml exec -T db-replica psql -U app -d sns -Atc "show recovery_min_apply_delay" | sed 's/^/recovery_min_apply_delay=/'
  for i in 1 2; do
    go run ./step2 -label "go delay=$delay #$i" | tee -a out2/result.txt
    LABEL="web delay=$delay #$i" node step2.mjs 50 | tee -a out2/result.txt
  done
done
(cd $SNS && docker compose --profile replica up -d --wait --force-recreate db-replica >/dev/null 2>&1)
docker compose -f $SNS/compose.yaml exec -T db psql -U app -d sns -Atc "delete from posts where body like 'day58 step2 %'" 

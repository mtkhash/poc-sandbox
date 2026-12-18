#!/bin/bash
# day58 ステップ1: タイムライン（Go に直、1 VU）を、primary で読む時と replica で読む時で2回ずつ。種は day57 のもの
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
mkdir -p out1
if [ "$(docker compose -f $SNS/compose.yaml exec -T db psql -U app -d sns -Atc "select count(*) from users where name='load0001'")" = 0 ]; then
  (time docker compose -f $SNS/compose.yaml exec -T db psql -q -v ON_ERROR_STOP=1 -U app -d sns < ../../day057/lab/seed.sql) 2>&1 | tail -3
fi
for mode in primary replica; do
  url=""; [ $mode = replica ] && url=postgres://sns_social:sns_social@db-replica:5432/sns
  (cd $SNS && DATABASE_URL_SOCIAL_READ=$url docker compose up -d --build --wait api >/dev/null 2>&1)
  for i in 1 2; do
    k6 run -q -e TARGET=go ../../day057/lab/step1.js 2>&1 | grep -E 'med=|reqs|phase:measure' | grep -A0 'phase:measure' | sed -n '1p;3p' | sed "s/^/$mode $i /" | tee -a out1/k6.txt
  done
done
(cd $SNS && docker compose up -d --wait api >/dev/null 2>&1)

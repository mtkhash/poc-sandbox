#!/bin/bash
# day58 ステップ4: タイムライン（Go に直、閉じたモデル。day57 の step2.js）を、全部 primary と replica で読む時で比べる。
# VU 50・100 を2回ずつ。負荷中に docker stats（db・db-replica・api）を6回取る。結果は out4/
set -u
cd "$(dirname "$0")"
SNS=../../products/sns
OUT=out4; mkdir -p $OUT; : > $OUT/results.ndjson; : > $OUT/stats.tsv
export ANTHROPIC_API_KEY= LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000
(cd $SNS && docker compose --profile replica up -d --wait db-replica >/dev/null 2>&1)
for mode in primary replica; do
  read=""; [ $mode = replica ] && read=postgres://sns_social:sns_social@db-replica:5432/sns
  (cd $SNS && DATABASE_URL_SOCIAL_READ=$read docker compose up -d --wait --force-recreate api >/dev/null 2>&1)
  for i in 1 2; do for v in 50 100; do
    label="$mode-$v-#$i"
    ( sleep 8; for j in 1 2 3 4 5 6; do
        docker stats --no-stream --format "{{.Name}}\t{{.CPUPerc}}" sns-api-1 sns-db-1 sns-db-replica-1 | sed "s/^/$label\t/" >> $OUT/stats.tsv
        sleep 1
      done ) &
    mon=$!
    k6 run -q -e MODE=closed -e VUS=$v ../../day057/lab/step2.js 2>>$OUT/k6.err | tail -1 | sed "s/^{/{\"label\":\"$label\",/" >> $OUT/results.ndjson
    wait $mon; sleep 3
  done; done
done
(cd $SNS && DATABASE_URL_SOCIAL_READ=postgres://sns_social:sns_social@db-replica:5432/sns docker compose up -d --wait --force-recreate api >/dev/null 2>&1)
python3 - <<'PY'
import json, collections
cpu = collections.defaultdict(lambda: collections.defaultdict(list))
for l in open("out4/stats.tsv"):
    lab, name, c = l.strip().split("\t")
    cpu[lab][name].append(float(c.rstrip("%")))
for l in open("out4/results.ndjson"):
    r = json.loads(l); c = cpu[r["label"]]
    avg = lambda n: sum(c[n]) / len(c[n]) if c[n] else 0
    print(f'{r["label"]}\trps={r["rps"]:.0f}\tp50={r["p50"]:.2f}\tp99={r["p99"]:.2f}\tfailed={r["failed"]}\tapi={avg("sns-api-1"):.0f}%\tdb={avg("sns-db-1"):.0f}%\treplica={avg("sns-db-replica-1"):.0f}%')
PY

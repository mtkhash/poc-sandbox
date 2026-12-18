#!/bin/bash
# day59 ステップ4: 列の名前を変えるマイグレーションを、負荷（step4.js、lb の2台）の間に行う。
#   bash step4.sh <ラベル> a      10 秒目に RENAME、続けて api → (ROLL_WAIT) → api2 を新版（LAB_POST_COLUMN=text）に作り直す
#   bash step4.sh <ラベル> b      10 秒目に expand・古い行の写し、api → api2 を新版に、最後に contract
#   bash step4.sh <ラベル> b-back (b) の逆（text → body）。終わると posts は body に戻る（列の並びは最後に step4-restore.sql で戻す）
# (c)(d) のロックの待ちは step4lock.sh。記録は out4/<ラベル>/
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
label=$1; mode=$2; out=out4/$label
rm -rf $out; mkdir -p $out
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
export ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000
ROLL_WAIT=${ROLL_WAIT:-11}
case $mode in
  a|b) old=body; new=text ;;
  b-back) old=text; new=body ;;
  *) echo "mode は a・b・b-back" >&2; exit 1 ;;
esac
psql() { (cd $SNS && docker compose exec -T db psql -U app -d sns -v ON_ERROR_STOP=1 "$@"); }
mark() { echo "$1 $(now)" >> $out/times.txt; }
# 旧版で2台を揃える
(cd $SNS && LAB_POST_COLUMN=$old docker compose --profile lb up -d --wait --force-recreate api api2 lb redis >/dev/null 2>&1)
echo "mode=$mode label=$label old=$old new=$new ROLL_WAIT=$ROLL_WAIT" > $out/times.txt
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
t0=$(now)
k6 run -e GO=http://127.0.0.1:8103 -e DURATION=${DUR:-40s} --console-output=$out/fail.log step4.js > $out/k6.txt 2>&1 &
k6pid=$!
mark k6_start
# k6 の setup（20 人のログイン）を待ってから数える
sleep 10
roll() {
  local svc=$1
  mark "recreate_begin $svc"
  (cd $SNS && LAB_POST_COLUMN=$new docker compose --profile lb up -d --wait --no-deps --force-recreate $svc) >> $out/compose.log 2>&1
  mark "recreate_end $svc"
}
if [ $mode = a ]; then
  mark rename_begin; psql < step4-rename.sql >> $out/sql.log 2>&1; mark rename_end
else
  sfx=; [ $mode = b-back ] && sfx=-back
  mark expand_begin; psql < step4-expand$sfx.sql >> $out/sql.log 2>&1; mark expand_end
  mark backfill_begin; psql < step4-backfill$sfx.sql >> $out/sql.log 2>&1; mark backfill_end
fi
roll api
# lb は refused を受けた台を fail_timeout（10 秒）外したまま。戻すまで待ってから2台目（ステップ2・3）
sleep $ROLL_WAIT
roll api2
if [ $mode != a ]; then
  sleep 2
  mark contract_begin; psql < step4-contract$sfx.sql >> $out/sql.log 2>&1; mark contract_end
fi
wait $k6pid || true
docker logs --since $since sns-api-1 > $out/api.log 2>&1
docker logs --since $since sns-api2-1 > $out/api2.log 2>&1
docker logs --since $since sns-lb-1 > $out/lb.log 2>&1
# Go は 500 の理由をログに出さないので、SQL のエラーは DB のログで数える
docker logs --since $since sns-db-1 > $out/db.log 2>&1
cat $out/sql.log
wc -l < $out/fail.log

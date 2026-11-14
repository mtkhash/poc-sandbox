#!/bin/bash
# day59 ステップ1: 負荷（step1.js）の 10 秒目に api を restart する。lb なら 25 秒目に api2 も。
#   bash step1.sh single 1      api 1台（Go に直 :8101）
#   bash step1.sh lb 1          api・api2・lb（Go 側は lb :8103、web も GO_API_URL=http://lb:8080）
# 記録は out1/<cond>-<n>/（k6.txt・fail.log・events.txt・times.txt・api.log・lb.log・edge.log）
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
cond=$1; n=$2; out=out1/$cond-$n
rm -rf $out; mkdir -p $out
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
GO=http://127.0.0.1:8101; [ $cond = lb ] && GO=http://127.0.0.1:8103
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
docker events --filter type=container --filter event=die --filter event=kill --filter event=stop --filter event=start \
  --format '{{.TimeNano}} {{.Action}} {{.Actor.Attributes.name}} exit={{index .Actor.Attributes "exitCode"}} sig={{index .Actor.Attributes "signal"}}' > $out/events.txt &
ev=$!
t0=$(now)
k6 run -e GO=$GO -e COOKIE="$(cat cookie.txt)" --console-output=$out/fail.log step1.js > $out/k6.txt 2>&1 &
k6pid=$!
echo "k6_start $t0" > $out/times.txt
restart() {
  local svc=$1
  echo "restart_begin $svc $(now)" >> $out/times.txt
  ( cd $SNS && /usr/bin/time -p docker compose restart $svc ) 2>> $out/restart-time.txt >/dev/null
  echo "restart_end $svc $(now)" >> $out/times.txt
}
sleep 10; restart api
if [ $cond = lb ]; then sleep $(( 25 - ($(now) - t0) / 1000 )); restart api2; fi
wait $k6pid || true
sleep 1; kill $ev
docker logs --since $since sns-api-1 > $out/api.log 2>&1
if [ $cond = lb ]; then docker logs --since $since sns-api2-1 > $out/api2.log 2>&1; docker logs --since $since sns-lb-1 > $out/lb.log 2>&1; fi
docker logs --since $since sns-edge-1 > $out/edge.log 2>&1
grep -E 'http_reqs\{|http_req_failed|dropped' $out/k6.txt
wc -l < $out/fail.log

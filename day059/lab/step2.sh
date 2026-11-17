#!/bin/bash
# day59 ステップ2: 止め方を替えて、負荷（step1.js）と SSE（step2/）をかけながら api を restart する。
#   bash step2.sh <ラベル> <lb|single>    止め方は呼ぶ側の環境変数（LAB_SHUTDOWN・SHUTDOWN_DRAIN・API_STOP_GRACE）
#   例: LAB_SHUTDOWN=kill bash step2.sh A-1 lb / LAB_SHUTDOWN=plain API_STOP_GRACE=10s bash step2.sh B-1 lb / bash step2.sh C-1 lb
# POST /posts（と、いいねの PUT・DELETE /posts/…/like）を LAB_SLOW で 300ms 遅らせ、SIGTERM の瞬間に処理中の書き込みがあるようにする。
# 10 秒目に api、lb なら 25 秒目に api2 を restart。記録は out2/<ラベル>/
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
label=$1; cond=$2; out=out2/$label
rm -rf $out; mkdir -p $out
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
export ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 LAB_SLOW_PATH=/posts LAB_SLOW=300ms
export LAB_SHUTDOWN=${LAB_SHUTDOWN:-} SHUTDOWN_DRAIN=${SHUTDOWN_DRAIN:-0s} API_STOP_GRACE=${API_STOP_GRACE:-30s}
if [ $cond = lb ]; then
  export GO_API_URL=http://lb:8080 NOTICE_REDIS_URL=redis://redis:6379
  GO=http://127.0.0.1:8103
  (cd $SNS && docker compose --profile lb --profile web up -d --wait --force-recreate api api2 lb redis web edge >/dev/null 2>&1)
else
  GO=http://127.0.0.1:8101
  (cd $SNS && docker compose --profile lb stop api2 lb >/dev/null 2>&1; docker compose --profile web up -d --wait --force-recreate api web edge >/dev/null 2>&1)
fi
echo "env LAB_SHUTDOWN=$LAB_SHUTDOWN SHUTDOWN_DRAIN=$SHUTDOWN_DRAIN API_STOP_GRACE=$API_STOP_GRACE cond=$cond" > $out/times.txt
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
docker events --filter type=container --filter event=die --filter event=kill --filter event=stop --filter event=start \
  --format '{{.TimeNano}} {{.Action}} {{.Actor.Attributes.name}} exit={{index .Actor.Attributes "exitCode"}} sig={{index .Actor.Attributes "signal"}}' > $out/events.txt &
ev=$!
go build -o $out/../sse ./step2
$out/../sse -base $GO -dur 30s > $out/sse.txt 2> $out/sse.err &
ssepid=$!
until grep -q start_ms $out/sse.txt 2>/dev/null; do sleep 0.2; done
t0=$(now)
k6 run -e GO=$GO -e COOKIE="$(cat cookie.txt)" --console-output=$out/fail.log step1.js > $out/k6.txt 2>&1 &
k6pid=$!
echo "k6_start $t0" >> $out/times.txt
restart() {
  local svc=$1
  echo "restart_begin $svc $(now)" >> $out/times.txt
  ( cd $SNS && /usr/bin/time -p docker compose restart $svc ) 2>> $out/restart-time.txt >/dev/null
  echo "restart_end $svc $(now)" >> $out/times.txt
}
sleep 10; restart api
if [ $cond = lb ]; then sleep $(( 25 - ($(now) - t0) / 1000 )); restart api2; fi
wait $k6pid || true
wait $ssepid || true
sleep 1; kill $ev
docker logs --since $since sns-api-1 > $out/api.log 2>&1
if [ $cond = lb ]; then docker logs --since $since sns-api2-1 > $out/api2.log 2>&1; docker logs --since $since sns-lb-1 > $out/lb.log 2>&1; fi
docker logs --since $since sns-edge-1 > $out/edge.log 2>&1
grep SUMMARY $out/sse.txt
wc -l < $out/fail.log

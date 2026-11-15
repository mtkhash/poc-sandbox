#!/bin/bash
# day59 ステップ3: 画面に負荷（step3.js）をかけながら web（と web2）を restart する。
#   bash step3.sh <ラベル> <single|two> [sse]    止め方は呼ぶ側の環境変数（LAB_WEB_SHUTDOWN・WEB_STOP_GRACE）
#   例: bash step3.sh 1-1 single / bash step3.sh 2-1 two / LAB_WEB_SHUTDOWN=plain bash step3.sh 3-1 two sse / bash step3.sh 4-1 two sse
# Go の /timeline を LAB_SLOW で 300ms 遅らせ、SIGTERM の瞬間に描いている途中の画面があるようにする。
# 10 秒目に web、web が直に答えるようになってから web2 を restart。sse なら BFF 経由の SSE を 50 本（step3/）。記録は out3/<ラベル>/
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
label=$1; cond=$2; sse=${3:-}; out=out3/$label
rm -rf $out; mkdir -p $out
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
export ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 LAB_SLOW_PATH=/timeline LAB_SLOW=300ms
export LAB_WEB_SHUTDOWN=${LAB_WEB_SHUTDOWN:-} WEB_STOP_GRACE=${WEB_STOP_GRACE:-10s}
if [ $cond = two ]; then
  export EDGE_WEB_UPSTREAMS="server web:3000; server web2:3000;"
  svcs="web web2 edge"; prof="--profile web --profile web2"
else
  export EDGE_WEB_UPSTREAMS="server web:3000;"
  svcs="web edge"; prof="--profile web"
  (cd $SNS && docker compose --profile web2 stop web2 >/dev/null 2>&1 || true)
fi
(cd $SNS && docker compose $prof up -d --wait api >/dev/null 2>&1 && docker compose $prof up -d --wait --force-recreate $svcs >/dev/null 2>&1)
# 起動の直後の1回目は遅いので、温めてから測る
for i in 1 2 3; do curl -s -o /dev/null -H "Cookie: $(cat cookie.txt)" http://localhost:8100/; done
echo "env LAB_WEB_SHUTDOWN=$LAB_WEB_SHUTDOWN WEB_STOP_GRACE=$WEB_STOP_GRACE ROLL_WAIT=${ROLL_WAIT:-0} cond=$cond sse=$sse" > $out/times.txt
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
docker events --filter type=container --filter event=die --filter event=kill --filter event=stop --filter event=start \
  --format '{{.TimeNano}} {{.Action}} {{.Actor.Attributes.name}} exit={{index .Actor.Attributes "exitCode"}} sig={{index .Actor.Attributes "signal"}}' > $out/events.txt &
ev=$!
if [ -n "$sse" ]; then
  go build -o out3/sse ./step3
  out3/sse -dur ${DUR:-40s} > $out/sse.txt 2> $out/sse.err &
  ssepid=$!
  until grep -q start_ms $out/sse.txt 2>/dev/null; do sleep 0.2; done
fi
t0=$(now)
k6 run -e DURATION=${DUR:-40s} -e COOKIE="$(cat cookie.txt)" --console-output=$out/fail.log step3.js > $out/k6.txt 2>&1 &
k6pid=$!
echo "k6_start $t0" >> $out/times.txt
restart() {
  local svc=$1
  echo "restart_begin $svc $(now)" >> $out/times.txt
  ( cd $SNS && /usr/bin/time -p docker compose $prof restart $svc ) 2>> $out/restart-time.txt >/dev/null
  echo "restart_end $svc $(now)" >> $out/times.txt
  # 戻ったか: edge を通さず、その台に直に聞く
  until docker exec sns-$svc-1 sh -c 'wget -q -O /dev/null http://$HOSTNAME:3000/login' 2>/dev/null; do sleep 0.1; done
  echo "ready $svc $(now)" >> $out/times.txt
}
sleep 10; restart web
# edge は、refused を受けた台を fail_timeout（既定 10 秒）外したまま。直に答えても edge が戻すまで待たないと、2台とも外れる。ROLL_WAIT 秒待つ
if [ $cond = two ]; then sleep ${ROLL_WAIT:-0}; restart web2; fi
wait $k6pid || true
[ -n "$sse" ] && { wait $ssepid || true; }
sleep 1; kill $ev
docker logs --since $since sns-web-1 > $out/web.log 2>&1
[ $cond = two ] && docker logs --since $since sns-web2-1 > $out/web2.log 2>&1
docker logs --since $since sns-edge-1 > $out/edge.log 2>&1
[ -n "$sse" ] && grep SUMMARY $out/sse.txt
wc -l < $out/fail.log

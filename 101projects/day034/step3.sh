#!/bin/sh
# ステップ3: バケツを Redis に寄せる。
# 前半: ステップ2と同じ4つの送り方を、Redis 版で測る（毎回 FLUSHALL でバケツを空に戻す）
# 後半: 上限に当たって 429 を返す所（1リクエストあたりの余計な仕事が見える所）の毎秒の数を、メモリ版と Redis 版で比べる
# 使い方: sh step3.sh   （products/sns で docker compose --profile lb up -d --build db api api2 redis lb が済んでいること）
cd "$(dirname "$0")/../products/sns" || exit 1
BRUTE=../../day031/brute.mjs
WORDS=../../day031/words.txt
head -100 "$WORDS" > /tmp/words100.txt
names=$(seq -f "u%g" 1 40 | paste -sd, -)

up() { # RATE_REDIS_URL の値（空ならメモリ版）
  RATE_REDIS_URL=$1 docker compose --profile lb up -d --force-recreate api api2 >/dev/null 2>&1
  until curl -s -o /dev/null "http://127.0.0.1:8101/v2/me" && curl -s -o /dev/null "http://127.0.0.1:8102/v2/me"; do sleep 0.3; done
}
flush() { docker compose --profile lb exec -T redis redis-cli FLUSHALL >/dev/null; }
summary='const r=JSON.parse(require("fs").readFileSync(0));console.log("試した",r.tried,"通った(401)",r.status.wrong??0,"止めた(429)",r.status.limited??0,"毎秒",r.perSec)'

echo "== Redis 版 =="
up redis://redis:6379
run() { label=$1; url=$2; shift 2; flush; printf "%-34s " "$label"; node $BRUTE --url "$url" --words /tmp/words100.txt --c 8 --secs 8 "$@" | node -e "$summary"; }
run "1台口 alice 1人に100回"     http://127.0.0.1:8101 --name alice
run "2台口 alice 1人に100回"     http://127.0.0.1:8103 --name alice
run "1台口 40人に分けて 4000回"   http://127.0.0.1:8101 --names "$names"
run "2台口 40人に分けて 4000回"   http://127.0.0.1:8103 --names "$names"
printf "%-34s " "api と api2 に交互（直に）"; flush
for i in $(seq 1 100); do p=$((8101 + i % 2)); curl -s -o /dev/null -w "%{http_code}\n" -X POST -H 'content-type: application/json' -d '{"name":"alice","password":"wrong-password-123"}' http://127.0.0.1:$p/tokens; done | sort | uniq -c | tr '\n' ' '; echo

echo "== 429 を返す所の毎秒（2000回、同時8、alice。3回） =="
cp ../../day031/words.txt /tmp/words2000.txt
for mode in "メモリ版:" "Redis 版:redis://redis:6379"; do
  label=${mode%%:*}; url=${mode#*:}
  for k in 1 2 3; do
    up "$url"; flush; printf "%-10s " "$label"
    node $BRUTE --url http://127.0.0.1:8101 --words /tmp/words2000.txt --c 8 --secs 20 --name alice | node -e "$summary"
  done
done

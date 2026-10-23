#!/bin/sh
# ステップ4: Redis が止まった時（stop = 落ちた、pause = 固まって返事がない）の振る舞いを、RATE_FAIL の3つ（open・closed・local）で測る。
# ブレーカー（RATE_REDIS_BREAK）は 0（毎回聞く）と 5s（失敗したら 5 秒は聞かない）の両方で測る。
# 本人のログインは、BFF と同じく合言葉付きで別の利用者の IP を伝える（総当たりと同じ IP に見えると、IP のバケツを使い切られて本人も止まるため）
# 各回: Go を作り直す → 本人を登録 → Redis に障害 → alice へ総当たり100回 → 本人のログイン → 障害を戻す
# 使い方: sh step4.sh   （products/sns で docker compose --profile lb up -d --build db api api2 redis lb が済んでいること）
cd "$(dirname "$0")/../products/sns" || exit 1
BRUTE=../../day031/brute.mjs
head -100 ../../day031/words.txt > /tmp/words100.txt
PW='correct-horse-battery-34'
C="docker compose --profile lb"

up() {
  RATE_FAIL=$1 RATE_REDIS_BREAK=$2 RATE_REDIS_URL=redis://redis:6379 $C up -d --build --force-recreate api api2 >/dev/null 2>&1
  until curl -s -o /dev/null "http://127.0.0.1:8101/v2/me" && curl -s -o /dev/null "http://127.0.0.1:8102/v2/me"; do sleep 0.3; done
}
login() { # 本人のログイン。ステータスと時間
  curl -s -o /dev/null -w "%{http_code} %{time_total}s" -X POST -H 'content-type: application/json' -H 'X-Proxy-Secret: local-only-proxy-secret-sns' -H 'X-Client-IP: 203.0.113.9' -d "{\"name\":\"legit34\",\"password\":\"$PW\"}" http://127.0.0.1:8103/tokens
}
fault() { case $1 in stop) $C stop redis >/dev/null 2>&1;; pause) $C pause redis >/dev/null 2>&1;; esac; }
heal() { case $1 in stop) $C start redis >/dev/null 2>&1; sleep 1;; pause) $C unpause redis >/dev/null 2>&1;; esac; $C exec -T redis redis-cli FLUSHALL >/dev/null; }
summary='const r=JSON.parse(require("fs").readFileSync(0));console.log("通った(401)",r.status.wrong??0,"止めた(429)",r.status.limited??0,"他",JSON.stringify(Object.fromEntries(Object.entries(r.status).filter(([k])=>!["wrong","limited"].includes(k)))),"毎秒",r.perSec)'

up open 0
curl -s -o /dev/null -X POST -H 'content-type: application/json' -d "{\"name\":\"legit34\",\"password\":\"$PW\",\"displayName\":\"legit34\"}" http://127.0.0.1:8103/users
printf "%-26s 本人 %s\n" "Redis 正常" "$(login)"
$C exec -T redis redis-cli FLUSHALL >/dev/null

for kind in stop pause; do
  for brk in 0 5s; do
    for mode in open closed local; do
      up $mode $brk
      fault $kind
      printf "%-5s break=%-3s %-6s 総当たり: " "$kind" "$brk" "$mode"
      node $BRUTE --url http://127.0.0.1:8103 --words /tmp/words100.txt --c 8 --secs 60 --name alice | node -e "$summary"
      printf "%-27s 本人 %s\n" "" "$(login)"
      heal $kind
    done
  done
done

#!/bin/sh
# ステップ2: 台ごとに数えると、ログインが上限を通る回数がどうなるか。day031 の brute.mjs を 1台（8101）と lb 経由の2台（8103）に向ける
# 前提: products/sns で docker compose --profile lb up -d --build db api api2 lb。毎回 api を再起動して、バケツを空に戻してから測る
# 使い方: sh step2.sh
cd "$(dirname "$0")/../products/sns" || exit 1
BRUTE=../../day031/brute.mjs
WORDS=../../day031/words.txt
head -100 "$WORDS" > /tmp/words100.txt
names=$(seq -f "u%g" 1 40 | paste -sd, -)

run() { # 説明 URL 追加の引数...
  label=$1; url=$2; shift 2
  docker compose --profile lb restart api api2 >/dev/null 2>&1
  until curl -s -o /dev/null "http://127.0.0.1:8101/v2/me" && curl -s -o /dev/null "http://127.0.0.1:8102/v2/me"; do sleep 0.3; done
  printf "%-34s " "$label"
  node $BRUTE --url "$url" --words /tmp/words100.txt --c 8 --secs 8 "$@" | node -e 'const r=JSON.parse(require("fs").readFileSync(0));console.log("試した",r.tried,"通った(401)",r.status.wrong??0,"止めた(429)",r.status.limited??0)'
}

run "1台  alice 1人に100回"        http://127.0.0.1:8101 --name alice
run "2台  alice 1人に100回"        http://127.0.0.1:8103 --name alice
run "1台  40人に分けて 4000回"      http://127.0.0.1:8101 --names "$names"
run "2台  40人に分けて 4000回"      http://127.0.0.1:8103 --names "$names"

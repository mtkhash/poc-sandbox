#!/bin/sh
# ステップ4: 3つの場面を流す。w1 は取った後に止まり、4秒後に起こす
set -e
cd "$(dirname "$0")/.."
go build -o step4/w ./step4
W=step4/w
scene() { # $1=題 $2=w1 の追加フラグ $3=unlock
  echo "### $1"
  $W reset
  export START_MS=$(python3 -c 'import time;print(int(time.time()*1000))')
  $W -name w1 -stop $2 -unlock $3 &
  sleep 0.2
  W1=$(pgrep -n -f 'step4/w -name w1')
  $W -name w2 -ttl 5s -work 3s -unlock $3 &
  sleep 3.8; kill -CONT "$W1"
  sleep 0.4
  $W -name w3 -unlock $3 &
  wait
  docker compose exec -T pg1 psql -U postgres -d bank -Atc "SELECT string_agg(worker || CASE WHEN holder_ok THEN '' ELSE '(持ち主でない)' END, ' → ' ORDER BY id) FROM jobs"
}
scene "素直な DEL" "" naive
scene "自分の時だけ消す" "" safe
scene "書く直前に GET で確かめる" "-check" safe
rm -f step4/w

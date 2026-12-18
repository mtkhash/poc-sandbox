#!/bin/sh
# ステップ5: ステップ4 と同じ場面（w1 は取った後に4秒止まる）を、番号の出し方と確認の有無で流す
set -e
cd "$(dirname "$0")/.."
go build -o step5/w ./step5
W=step5/w
scene() { # $1=etcd|redis $2=true|false（書き込み先で確認するか） $3=true|false（取ったらすぐ知らせるか）
  echo "### lock=$1 fence=$2 claim=${3:-false}"
  $W reset
  export START_MS=$(python3 -c 'import time;print(int(time.time()*1000))')
  $W -name w1 -lock $1 -fence=$2 -claim=${3:-false} -stop &
  sleep 0.2
  W1=$(pgrep -n -f 'step5/w -name w1')
  $W -name w2 -lock $1 -fence=$2 -claim=${3:-false} -ttl 5s -work 3s &
  sleep 3.8; kill -CONT "$W1"
  sleep 0.4
  $W -name w3 -lock $1 -fence=$2 -claim=${3:-false} &
  wait
  docker compose exec -T pg1 psql -U postgres -d bank -Atc "SELECT string_agg(worker || '(' || token || ')', ' → ' ORDER BY id) FROM jobs"
}
scene etcd false
scene etcd true
scene redis true
scene etcd true true
scene redis true true
rm -f step5/w

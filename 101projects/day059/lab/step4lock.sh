#!/bin/bash
# day59 ステップ4 (c)(d): 長い読み取りのトランザクションの後ろで ALTER がロックを待つと、後から来た読み取りも並ぶか。
#   bash step4lock.sh <ラベル> c   ALTER をそのまま（lock_timeout なし）
#   bash step4lock.sh <ラベル> d   ALTER を lock_timeout 1s で、失敗したら 1 秒おいてやり直す
# 負荷は GET /timeline 180 RPS だけ（全部の要求を記録）。10 秒目に 10 秒開いたままのトランザクション、11 秒目に ALTER。記録は out4/<ラベル>/
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
label=$1; mode=$2; out=out4/$label
case $mode in c|d) ;; *) echo "mode は c・d" >&2; exit 1 ;; esac
rm -rf $out; mkdir -p $out
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
export ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000
psql() { (cd $SNS && docker compose exec -T db psql -U app -d sns "$@"); }
mark() { echo "$1 $(now)" >> $out/times.txt; }
(cd $SNS && docker compose --profile lb up -d --wait --force-recreate api api2 lb redis >/dev/null 2>&1)
echo "mode=$mode label=$label" > $out/times.txt
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
k6 run -e GO=http://127.0.0.1:8103 -e DURATION=${DUR:-40s} -e RATE_POST=0 -e ALL=1 -e PRE_VUS=2000 --console-output=$out/fail.log step4.js > $out/k6.txt 2>&1 &
k6pid=$!
mark k6_start
sleep 10
# 読むだけのトランザクション。posts に ACCESS SHARE を持ったまま 10 秒（pg_sleep の間も、確定までロックは離さない）
mark long_begin
psql -c "BEGIN" -c "SELECT count(*) FROM posts" -c "SELECT pg_sleep(10)" -c "COMMIT" > $out/long.log 2>&1 &
longpid=$!
sleep 1
snap() {
  psql -Atc "SELECT '$1', (SELECT count(*) FROM pg_locks WHERE NOT granted), (SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock'), (SELECT string_agg(DISTINCT left(query, 40), ' | ') FROM pg_stat_activity WHERE wait_event_type = 'Lock')" >> $out/locks.txt 2>&1
}
( sleep 1; snap 12s; sleep 3; snap 15s; sleep 4; snap 19s; sleep 3; snap 22s ) &
snappid=$!
mark alter_begin
if [ $mode = c ]; then
  psql -c "ALTER TABLE posts ADD COLUMN lab_x int" >> $out/alter.log 2>&1
  echo "attempt 1 ok $(now)" >> $out/alter.log
else
  n=0
  until psql -v ON_ERROR_STOP=1 -c "SET lock_timeout = '1s'" -c "ALTER TABLE posts ADD COLUMN lab_x int" >> $out/alter.log 2>&1; do
    n=$((n + 1)); echo "attempt $n failed $(now)" >> $out/alter.log; sleep 1
  done
  echo "attempt $((n + 1)) ok $(now)" >> $out/alter.log
fi
mark alter_end
wait $longpid || true
mark long_end
wait $snappid || true
wait $k6pid || true
psql -c "SET lock_timeout = '5s'" -c "ALTER TABLE posts DROP COLUMN lab_x" >> $out/alter.log 2>&1
docker logs --since $since sns-db-1 > $out/db.log 2>&1
cat $out/alter.log $out/locks.txt

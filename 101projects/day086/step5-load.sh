#!/bin/sh
# ステップ5: 集計を 26 秒繰り返す間に、pgbench（PG の箱の中、4 接続）で利用者の問い合わせを 30 秒流し、応答時間を比べる
# sh step5-load.sh > step5-load.txt（Mac から。pgbench は PG の箱の Alpine のものを使う）
cd "$(dirname "$0")"
docker compose exec -T duck cp /work/day086/step5-lookup.sql /data/
for m in none pg attach pq; do
  docker compose exec -T pg sh -c 'rm -f /data/pgb.*'
  docker compose exec -T pg pgbench -U postgres -n -c 4 -j 2 -T 30 -f /data/step5-lookup.sql -l --log-prefix=/data/pgb sns > /tmp/day86-pgb.out 2>&1 &
  b=$!
  sleep 2
  k=0
  [ $m != none ] && k=$(docker compose exec -T duck sh step5.sh loop $m 26)
  wait $b
  tps=$(awk '/^tps/{printf "%.0f", $3}' /tmp/day86-pgb.out)
  # pgbench のログ: client 番号・取引の番号・応答時間(µs)・スクリプト番号・時刻(秒)・時刻(µs)
  r=$(docker compose exec -T duck sh -c "cat /data/pgb.* | duckdb -noheader -list -c \"SELECT printf('p50 %.2f p95 %.2f p99 %.2f 最大 %.1f ms', quantile_cont(lat, 0.5)/1000, quantile_cont(lat, 0.95)/1000, quantile_cont(lat, 0.99)/1000, max(lat)/1000) FROM read_csv('/dev/stdin', delim=' ', header=false, columns={cl:'INT', tx:'INT', lat:'BIGINT', sc:'INT', s:'BIGINT', us:'BIGINT'})\"")
  echo "$m	集計 $k 回	tps $tps	$r"
done
docker compose exec -T pg sh -c 'rm -f /data/pgb.*'
rm -f /tmp/day86-pgb.out

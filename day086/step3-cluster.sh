#!/bin/sh
# ステップ3: COPY した表は ts の順が少し崩れていた。CLUSTER で並べ直して BRIN を測り直す
cd /data
P() { psql -h pg -U postgres -d logs -At -c "$1"; }
W="ts >= '2026-12-04 10:00+00' AND ts < '2026-12-04 11:00+00'"
cnt() { P "SELECT count(DISTINCT (ctid::text::point)[0]::int/128) FROM logs WHERE $W"; }
echo "並べ直す前: 1 時間分が入っている 128 ページの範囲 $(cnt) 個"
P "CREATE INDEX logs_ts_btree ON logs (ts)" >/dev/null
s=$(date +%s.%N); P "CLUSTER logs USING logs_ts_btree" >/dev/null; e=$(date +%s.%N)
echo "CLUSTER $(awk -v s=$s -v e=$e 'BEGIN{printf "%.1f", e-s}') 秒"
P "DROP INDEX logs_ts_btree" >/dev/null; P "CREATE INDEX logs_ts_brin ON logs USING brin (ts)" >/dev/null; P "VACUUM ANALYZE logs" >/dev/null
echo "並べ直した後: 1 時間分が入っている範囲 $(cnt) 個・相関 $(P "SELECT correlation FROM pg_stats WHERE tablename='logs' AND attname='ts'")"
t=$( (printf '%s\n' '\timing on'; for i in $(seq 11); do echo "SELECT count(*), avg(duration_ms) FROM logs WHERE $W;"; done) | psql -h pg -U postgres -d logs | awk '/^Time:/{print $2}' | sort -n | sed -n 6p)
echo "PG BRIN（並べ直した後） 真ん中 $t ms"
P "EXPLAIN (ANALYZE, BUFFERS, COSTS off, TIMING off) SELECT count(*), avg(duration_ms) FROM logs WHERE $W" | grep -E 'Buffers|Removed|Heap Blocks' | head -3
P "DROP INDEX logs_ts_brin" >/dev/null

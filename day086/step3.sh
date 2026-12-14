#!/bin/sh
# ステップ3: 1 時間分の件数と平均を、時刻順・ばらばらの Parquet と、PG（索引なし・B-tree・BRIN）で比べる（11 回の真ん中）
# docker compose exec -T duck sh step3.sh > step3.txt
cd /data
W="ts >= '2026-12-04 10:00+00' AND ts < '2026-12-04 11:00+00'"
Q="SELECT count(*), round(avg(duration_ms), 2) FROM SRC WHERE $W"
run() { for i in $(seq 11); do echo "$1;"; done; }
stat3() { sort -n | awk '{a[NR]=$1} END{printf "最小 %.1f 真ん中 %.1f 最大 %.1f ms\n", a[1], a[6], a[NR]}'; }
duck() { echo "$1	$( (echo .timer on; run "$(echo "$Q" | sed "s|SRC|'$2'|")") | duckdb | awk '/Run Time/{print $5*1000}' | stat3)"; }
pgq() { echo "$1	$( (printf '%s\n' '\timing on'; run "$(echo "$Q" | sed 's|SRC|logs|')") | psql -h pg -U postgres -d logs | awk '/^Time:/{print $2}' | stat3)"
  psql -h pg -U postgres -d logs -At -c "EXPLAIN (ANALYZE, BUFFERS, COSTS off, TIMING off) $(echo "$Q" | sed 's|SRC|logs|')" | grep -E 'Scan|Buffers|Rows Removed|Heap Blocks' | head -4 | sed 's/^/    /'; }
P() { psql -h pg -U postgres -d logs -At -c "$1"; }

[ -f logs-shuffled.parquet ] || duckdb -c "SET temp_directory='/data/tmp'; COPY (SELECT * FROM 'logs.parquet' ORDER BY random()) TO 'logs-shuffled.parquet' (FORMAT parquet, COMPRESSION zstd)"
echo "# 結果（同じか）"
echo "$Q" | sed "s|SRC|'logs.parquet'|" | duckdb -noheader -list
echo "$Q" | sed "s|SRC|'logs-shuffled.parquet'|" | duckdb -noheader -list
echo "$Q" | sed 's|SRC|logs|' | psql -h pg -U postgres -d logs -At
echo
echo "# 範囲が重なる行グループの数（ts の min/max）"
for f in logs.parquet logs-shuffled.parquet; do
  duckdb -noheader -list -c "SELECT '$f', count(*) FILTER (WHERE stats_max_value::TIMESTAMPTZ >= '2026-12-04 10:00+00' AND stats_min_value::TIMESTAMPTZ < '2026-12-04 11:00+00'), count(*) FROM parquet_metadata('$f') WHERE path_in_schema = 'ts'"
done
echo
echo "# 時間"
duck 'DuckDB×時刻順の Parquet' logs.parquet
duck 'DuckDB×ばらばらの Parquet' logs-shuffled.parquet
pgq 'PG 索引なし'
s=$(date +%s.%N); P "CREATE INDEX logs_ts_btree ON logs (ts)" >/dev/null; e=$(date +%s.%N)
echo "B-tree を作る $(awk -v s=$s -v e=$e 'BEGIN{printf "%.1f", e-s}') 秒・大きさ $(P "SELECT pg_size_pretty(pg_relation_size('logs_ts_btree'))")"
P "ANALYZE logs" >/dev/null
pgq 'PG B-tree'
P "DROP INDEX logs_ts_btree" >/dev/null
s=$(date +%s.%N); P "CREATE INDEX logs_ts_brin ON logs USING brin (ts)" >/dev/null; e=$(date +%s.%N)
echo "BRIN を作る $(awk -v s=$s -v e=$e 'BEGIN{printf "%.1f", e-s}') 秒・大きさ $(P "SELECT pg_size_pretty(pg_relation_size('logs_ts_brin'))")"
P "ANALYZE logs" >/dev/null
pgq 'PG BRIN'
P "DROP INDEX logs_ts_brin" >/dev/null
echo
echo "# 列の数で変わるか（時刻順の Parquet、1 時間分）"
for cols in 'count(*)' 'count(trace_id)' '*'; do
  q="SELECT $cols FROM 'logs.parquet' WHERE $W"
  [ "$cols" = '*' ] && q="SELECT max(COLUMNS(*)::VARCHAR) FROM 'logs.parquet' WHERE $W"
  echo "$cols	$( (echo .timer on; run "$q") | duckdb | awk '/Run Time/{print $5*1000}' | stat3)"
done

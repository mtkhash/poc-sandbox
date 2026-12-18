#!/bin/sh
# ステップ2: Q1 を 11 回ずつ測って真ん中（数十 ms はぶれるので）。Q2 の PG の計画も見る
cd /data
q='SELECT status, count(*) FROM SRC GROUP BY 1 ORDER BY 1'
run() { for i in $(seq 11); do echo "$1;"; done; }
p=$( (printf '%s\n' '\timing on'; run "$(echo "$q" | sed 's/SRC/logs/')") | psql -h pg -U postgres -d logs | awk '/^Time:/{print $2}' | sort -n)
d=$( (echo .timer on; run "$(echo "$q" | sed "s/SRC/'logs.parquet'/")") | duckdb | awk '/Run Time/{print $5*1000}' | sort -n)
echo "PostgreSQL Q1 11 回: 最小 $(echo "$p" | head -1) 真ん中 $(echo "$p" | sed -n 6p) 最大 $(echo "$p" | tail -1) ms"
echo "DuckDB×Parquet(zstd) Q1 11 回: 最小 $(echo "$d" | head -1) 真ん中 $(echo "$d" | sed -n 6p) 最大 $(echo "$d" | tail -1) ms"
echo
echo "# Q2 の PG の計画"
psql -h pg -U postgres -d logs -c "EXPLAIN (ANALYZE, COSTS off, TIMING off) SELECT date_trunc('hour', ts) AS h, route, percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms) FROM logs GROUP BY 1, 2"
psql -h pg -U postgres -d logs -c "EXPLAIN (ANALYZE, COSTS off, TIMING off) SELECT date_trunc('hour', ts) AS h, route, avg(duration_ms) FROM logs GROUP BY 1, 2" | tail -3

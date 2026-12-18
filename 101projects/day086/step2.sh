#!/bin/sh
# ステップ2: 3 本の集計を、PG の表と DuckDB（Parquet・自前のファイル・CSV・NDJSON）で 3 回ずつ測る（温まった状態の真ん中を使う）
# docker compose exec -T duck sh step2.sh > step2.txt
cd /data
Q1='SELECT status, count(*) AS n FROM SRC GROUP BY 1 ORDER BY 1'
Q2D='SELECT date_trunc($$hour$$, ts) AS h, route, quantile_cont(duration_ms, 0.95) AS p95 FROM SRC GROUP BY 1, 2 ORDER BY 1, 2'
Q2P='SELECT date_trunc($$hour$$, ts) AS h, route, percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms) AS p95 FROM SRC GROUP BY 1, 2 ORDER BY 1, 2'
Q3='SELECT user_id, count(*) AS n FROM SRC WHERE level = $$ERROR$$ GROUP BY 1 ORDER BY n DESC, user_id LIMIT 10'
COLS="columns={ts:'TIMESTAMPTZ',service:'VARCHAR',level:'VARCHAR',body:'VARCHAR',method:'VARCHAR',route:'VARCHAR',path:'VARCHAR',status:'SMALLINT',user_id:'VARCHAR',duration_ms:'INTEGER',trace_id:'VARCHAR',span_id:'VARCHAR'}"
sub() { echo "$1" | sed "s|SRC|$2|; s|\\\$\\\$|'|g"; }
med() { sort -n | sed -n 2p; }

duck() { # 名前 FROM の中身 [DB のファイル]
  for q in Q1 Q2 Q3; do
    eval "s=\$$q"; [ "$q" = Q2 ] && s=$Q2D
    sql=$(sub "$s" "$2")
    ms=$( (echo ".timer on"; for i in 1 2 3; do echo "$sql;"; done) | duckdb ${3:+-readonly $3} 2>&1 | awk '/Run Time/{printf "%.0f\n", $5*1000}' | med)
    echo "$1	$q	$ms ms"
  done
}
pg() {
  for q in Q1 Q2 Q3; do
    eval "s=\$$q"; [ "$q" = Q2 ] && s=$Q2P
    sql=$(sub "$s" logs)
    ms=$( (printf '%s\n' '\timing on'; for i in 1 2 3; do echo "$sql;"; done) | psql -h pg -U postgres -d logs 2>&1 | awk '/^Time:/{printf "%.0f\n", $2}' | med)
    w=$(psql -h pg -U postgres -d logs -At -c "EXPLAIN $sql" | grep -o 'Workers Planned: [0-9]*' | head -1)
    echo "PostgreSQL	$q	$ms ms	${w:-並列なし}"
  done
}
pg
duck 'DuckDB×Parquet(zstd)' "'logs.parquet'"
duck 'DuckDB×Parquet(snappy)' "'logs-snappy.parquet'"
duck 'DuckDB×自前のファイル' logs logs.duckdb
duck 'DuckDB×CSV' "read_csv('logs.csv')"
duck 'DuckDB×NDJSON' "read_json('logs.ndjson', $COLS)"
echo
echo "# 結果が同じか（Q3 の上位）"
sub "$Q3" logs | psql -h pg -U postgres -d logs -At -F ' ' | head -3
sub "$Q3" "'logs.parquet'" | duckdb -noheader -list -separator ' ' | head -3

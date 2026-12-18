#!/bin/sh
# ステップ1: 1,000 万行の NDJSON を CSV・Parquet・PostgreSQL に置き、大きさと書く時間を比べる
# docker compose exec -T duck sh step1.sh
set -e
cd /data
T() { s=$(date +%s.%N); eval "$2"; e=$(date +%s.%N); awk -v n="$1" -v s="$s" -v e="$e" 'BEGIN{printf "時間\t%s\t%.1f 秒\n", n, e-s}'; }
T 'ndjson を表に読む（DuckDB のファイル）' "rm -f logs.duckdb; duckdb logs.duckdb -c \"CREATE TABLE logs AS SELECT * FROM read_json('logs.ndjson', columns={ts:'TIMESTAMPTZ',service:'VARCHAR',level:'VARCHAR',body:'VARCHAR',method:'VARCHAR',route:'VARCHAR',path:'VARCHAR',status:'SMALLINT',user_id:'VARCHAR',duration_ms:'INTEGER',trace_id:'VARCHAR',span_id:'VARCHAR'})\""
T 'CSV に書く' "duckdb logs.duckdb -c \"COPY logs TO 'logs.csv' (HEADER)\""
T 'Parquet（zstd）に書く' "duckdb logs.duckdb -c \"COPY logs TO 'logs.parquet' (FORMAT parquet, COMPRESSION zstd)\""
T 'Parquet（snappy）に書く' "duckdb logs.duckdb -c \"COPY logs TO 'logs-snappy.parquet' (FORMAT parquet, COMPRESSION snappy)\""
T 'Parquet（圧縮なし）に書く' "duckdb logs.duckdb -c \"COPY logs TO 'logs-raw.parquet' (FORMAT parquet, COMPRESSION uncompressed)\""
T 'NDJSON を gzip' "gzip -kf logs.ndjson"
psql -h pg -U postgres -d logs -q -c "DROP TABLE IF EXISTS logs" -c "CREATE TABLE logs (ts timestamptz, service text, level text, body text, method text, route text, path text, status smallint, user_id text, duration_ms int, trace_id text, span_id text)"
T 'PostgreSQL に COPY' "psql -h pg -U postgres -d logs -q -c \"COPY logs FROM '/data/logs.csv' (FORMAT csv, HEADER)\""
T 'PostgreSQL の VACUUM ANALYZE' "psql -h pg -U postgres -d logs -q -c 'VACUUM ANALYZE logs'"
echo
for f in logs.ndjson logs.ndjson.gz logs.csv logs.parquet logs-snappy.parquet logs-raw.parquet logs.duckdb; do echo "大きさ	$f	$(stat -c %s $f)"; done
psql -h pg -U postgres -d logs -At -F '	' -c "SELECT '大きさ', 'PostgreSQL の表', pg_table_size('logs')" -c "SELECT '行の長さの平均', 'PostgreSQL', avg(pg_column_size(l.*))::int FROM (SELECT * FROM logs LIMIT 100000) l"
echo
echo "# Parquet（zstd）の列ごとの大きさ（圧縮後のバイト・行グループの数）"
duckdb -csv -c "SELECT path_in_schema AS 列, sum(total_compressed_size) AS 圧縮後, sum(total_uncompressed_size) AS 圧縮前, count(*) AS 行グループ, any_value(encodings) AS 符号化 FROM parquet_metadata('logs.parquet') GROUP BY 1 ORDER BY 2 DESC"

#!/bin/sh
# ステップ4: trace_id で 1 行を引く・1 人分（user_id）を消す。行の形が得意な仕事を両方にやらせる
# docker compose exec -T duck sh step4.sh > step4.txt
cd /data
P() { psql -h pg -U postgres -d logs -At -c "$1"; }
st() { sort -n | awk '{a[NR]=$1} END{m=int((NR+1)/2); printf "最小 %.1f 真ん中 %.1f 最大 %.1f ms（%d 回）\n", a[1], a[m], a[NR], NR}'; }
dk() { (echo .timer on; for i in $(seq $2); do echo "$1;"; done) | duckdb $3 | awk '/Run Time/{print $5*1000}' | st; }
pk() { (printf '%s\n' '\timing on'; for i in $(seq $2); do echo "$1;"; done) | psql -h pg -U postgres -d logs | awk '/^Time:/{print $2}' | st; }
sec() { s=$(date +%s.%N); eval "$1" >/dev/null; e=$(date +%s.%N); awk -v s=$s -v e=$e 'BEGIN{printf "%.2f 秒", e-s}'; }

T=$(duckdb -noheader -list -c "SELECT trace_id FROM 'logs.parquet' LIMIT 1 OFFSET 5000000")
echo "# trace_id で 1 行（$T）"
q="SELECT ts, service, body FROM SRC WHERE trace_id = '$T'"
echo "DuckDB×Parquet	$(dk "$(echo "$q" | sed "s|SRC|'logs.parquet'|")" 11)"
echo "DuckDB×自前のファイル	$(dk "$(echo "$q" | sed "s|SRC|logs|")" 11 '-readonly logs.duckdb')"
echo "PG 索引なし	$(pk "$(echo "$q" | sed 's|SRC|logs|')" 3)"
echo "PG の B-tree を作る $(sec 'P "CREATE INDEX logs_trace ON logs (trace_id)"')・$(P "SELECT pg_size_pretty(pg_relation_size('logs_trace'))")"
echo "PG B-tree	$(pk "$(echo "$q" | sed 's|SRC|logs|')" 11)"
P "EXPLAIN (ANALYZE, BUFFERS, COSTS off, TIMING off) $(echo "$q" | sed 's|SRC|logs|')" | grep -E 'Buffers' | head -1
P "DROP INDEX logs_trace" >/dev/null

echo
echo "# 1 人分を消す（3 人、それぞれ 1 回）"
for u in u000101 u000102 u000103; do
  n=$(P "SELECT count(*) FROM logs WHERE user_id = '$u'")
  l0=$(P "SELECT pg_current_wal_lsn()")
  t=$(sec "P \"DELETE FROM logs WHERE user_id = '$u'\"")
  wal=$(P "SELECT pg_size_pretty(pg_wal_lsn_diff(pg_current_wal_lsn(), '$l0'))")
  echo "PG DELETE（索引なし） $u $n 行	$t	WAL $wal"
done
echo "PG の表の大きさ（消した後、VACUUM 前） $(P "SELECT pg_size_pretty(pg_table_size('logs'))")"
src=logs.parquet
for u in u000101 u000102 u000103; do
  t=$(sec "duckdb -c \"COPY (SELECT * FROM '$src' WHERE user_id <> '$u') TO 'logs-new.parquet' (FORMAT parquet, COMPRESSION zstd)\"")
  mv logs-new.parquet logs-erased.parquet; src=logs-erased.parquet
  echo "Parquet を書き直す $u	$t	$(stat -c %s logs-erased.parquet) バイト"
done
echo "書き直した Parquet の行数 $(duckdb -noheader -list -c "SELECT count(*) FROM 'logs-erased.parquet'")・PG の行数 $(P 'SELECT count(*) FROM logs')"
cp logs.duckdb logs-del.duckdb
for u in u000101 u000102 u000103; do
  echo "DuckDB の自前のファイルで DELETE $u	$(sec "duckdb logs-del.duckdb -c \"DELETE FROM logs WHERE user_id = '$u'\"")"
done
echo "自前のファイルの大きさ 前 $(stat -c %s logs.duckdb)・後 $(stat -c %s logs-del.duckdb)"
echo "CHECKPOINT $(sec "duckdb logs-del.duckdb -c 'CHECKPOINT'")・後 $(stat -c %s logs-del.duckdb)"
rm -f logs-del.duckdb logs-del.duckdb.wal

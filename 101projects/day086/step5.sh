#!/bin/sh
# ステップ5: SNS の形の DB を、PG で直接・DuckDB の ATTACH・書き出した Parquet で集計し、その間の利用者の問い合わせの応答時間を見る
# docker compose exec -T duck sh step5.sh > step5.txt（利用者の問い合わせへの影響は step5-load.sh）
cd /data
ATT="INSTALL postgres; LOAD postgres; ATTACH 'host=pg user=postgres password=lab dbname=sns' AS sns (TYPE postgres, READ_ONLY);"
QA_PG="SELECT date_trunc('day', created_at) AS d, count(*) FROM posts GROUP BY 1 ORDER BY 1"
QB_PG="SELECT p.id, count(*) AS n FROM likes l JOIN posts p ON p.id = l.post_id GROUP BY 1 ORDER BY n DESC, 1 LIMIT 10"
qa() { echo "$QA_PG" | sed "s|FROM posts|FROM $1|"; }
qb() { echo "$QB_PG" | sed "s|FROM likes l JOIN posts p|FROM $2 l JOIN $1 p|"; }
st() { sort -n | awk '{a[NR]=$1} END{m=int((NR+1)/2); printf "最小 %.0f 真ん中 %.0f 最大 %.0f ms（%d 回）\n", a[1], a[m], a[NR], NR}'; }
pg_once() { (printf '%s\n' '\timing on'; echo "$QA_PG;"; echo "$QB_PG;") | psql -h pg -U postgres -d sns | awk '/^Time:/{s+=$2} END{print s}'; }
attach_once() { (echo "$ATT"; echo .timer on; echo "$(qa sns.posts);"; echo "$(qb sns.posts sns.likes);") | duckdb 2>&1 | awk '/Run Time/{s+=$5*1000} END{print s}'; }
pq_once() { (echo .timer on; echo "$(qa "'posts.parquet'");"; echo "$(qb "'posts.parquet'" "'likes.parquet'");") | duckdb | awk '/Run Time/{s+=$5*1000} END{print s}'; }

if [ "$1" = loop ]; then end=$(( $(date +%s) + $3 )); k=0; while [ $(date +%s) -lt $end ]; do ${2}_once >/dev/null; k=$((k+1)); done; echo $k; exit; fi

echo "# 結果が同じか（上位 3）"
echo "$QB_PG" | psql -h pg -U postgres -d sns -At | head -3
(echo "$ATT"; echo "$(qb sns.posts sns.likes);") | duckdb -noheader -list 2>/dev/null | tail -10 | head -3

echo
echo "# 書き出し（PG → Parquet）"
s=$(date +%s.%N)
(echo "$ATT"; echo "COPY sns.posts TO 'posts.parquet' (FORMAT parquet, COMPRESSION zstd); COPY sns.likes TO 'likes.parquet' (FORMAT parquet, COMPRESSION zstd);") | duckdb >/dev/null
e=$(date +%s.%N)
echo "書き出し $(awk -v s=$s -v e=$e 'BEGIN{printf "%.1f", e-s}') 秒・posts.parquet $(stat -c %s posts.parquet)・likes.parquet $(stat -c %s likes.parquet) バイト"
psql -h pg -U postgres -d sns -At -c "SELECT 'PG の posts', pg_total_relation_size('posts'), 'likes', pg_total_relation_size('likes')"

echo
echo "# 集計 2 本の合計（単独で 5 回）"
for m in pg attach pq; do echo "$m	$(for i in 1 2 3 4 5; do ${m}_once; done | st)"; done
echo "（ATTACH は拡張の読み込みと接続を含まない。.timer は問い合わせごと）"


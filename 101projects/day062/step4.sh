#!/usr/bin/env bash
# day62 ステップ4: PREPARE と手元での埋め込み（pgx の既定と simple、go-sql-driver の既定と interpolateParams）
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe")
PGD="host=127.0.0.1 user=app dbname=lab sslmode=disable"
MYD="app:app@tcp(127.0.0.1:3306)/lab"
for m in cache simple; do
  ./cap.sh step4-pg-$m day62-pg-1 5432 "${P[@]}" --network container:day62-pg-1 alpine:3 /probe pgprep "$PGD" $m >/dev/null
  echo "=== pgx $m（向き・メッセージ・文・値）"
  ./ts.sh step4-pg-$m -Y "pgsql && !(pgsql.type==\"Startup message\") && !(pgsql.type contains \"Parameter status\")" -T fields -e tcp.srcport -e pgsql.type -e pgsql.statement -e pgsql.query -e pgsql.val.data -e pgsql.format | cut -c1-170
done
for q in "" "?interpolateParams=true"; do
  ./cap.sh step4-my$q day62-mysql-1 3306 "${P[@]}" --network container:day62-mysql-1 alpine:3 /probe myprep "$MYD$q" >/dev/null
  echo "=== go-sql-driver [${q:-既定}]（向き・コマンド・文）"
  ./ts.sh "step4-my$q" -Y "mysql.command" -T fields -e tcp.srcport -e mysql.command -e mysql.query -e mysql.stmt_id | cut -c1-150
  echo "   パケット: $(./ts.sh "step4-my$q" -Y 'tcp.len>0' | wc -l | tr -d ' ')（中身のあるもの）"
done
echo "=== 速さ（1000回、p50/p95）"
for i in 1 2 3; do
  echo "--- $i"
  for m in cache simple; do echo "pg $m   同じマシン: $("${P[@]}" --network container:day62-pg-1 alpine:3 /probe bench pg "$PGD" $m)  Mac: $(./probe/probe-mac bench pg "host=127.0.0.1 port=5462 user=app password=app dbname=lab sslmode=disable" $m)"; done
  for q in "" "?interpolateParams=true"; do echo "my ${q:-既定} 同じマシン: $("${P[@]}" --network container:day62-mysql-1 alpine:3 /probe bench my "$MYD$q" -)  Mac: $(./probe/probe-mac bench my "app:app@tcp(127.0.0.1:3362)/lab$q" -)"; done
done

#!/usr/bin/env bash
# day61 ステップ1: DSN の書き方ごとに、サーバーから見てソケットか TCP かを出す
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe")
PGN=(--network container:day61-pg-1 -v day61_pgsock:/var/run/postgresql)
MYN=(--network container:day61-mysql-1 -v day61_mysock:/var/run/mysqld)
for d in "user=app password=app dbname=lab" "host=/var/run/postgresql user=app password=app dbname=lab" "host=localhost user=app password=app dbname=lab" "host=127.0.0.1 user=app password=app dbname=lab"; do
  echo "pgx [$d] -> $("${P[@]}" "${PGN[@]}" alpine:3 /probe pg "$d" 2>&1)"; done
for d in "app:app@/lab" "app:app@tcp(localhost:3306)/lab" "app:app@unix(/var/run/mysqld/mysqld.sock)/lab"; do
  echo "go-mysql [$d] -> $("${P[@]}" "${MYN[@]}" alpine:3 /probe mysql "$d" 2>&1)"; done
Q="select CONNECTION_TYPE, PROCESSLIST_HOST from performance_schema.threads where PROCESSLIST_ID = connection_id()"
for h in "" "-hlocalhost" "-h127.0.0.1"; do
  echo "mysql CLI [$h] -> $(docker compose exec -T mysql mysql -uapp -papp $h -N -e "$Q" 2>&1 | grep -v Warning)"; done
for h in "" "-hlocalhost" "-h127.0.0.1"; do
  echo "psql [$h] -> $(docker compose exec -T -e PGPASSWORD=app pg psql -U app -d lab $h -Atc "select coalesce(inet_client_addr()::text, 'socket')" 2>&1)"; done
echo "Mac から ./hostsock: $(ls -A hostsock)"
echo "Mac から pgx で TCP: $(./probe/probe-mac pg 'host=127.0.0.1 port=5461 user=app password=app dbname=lab' 2>&1)"

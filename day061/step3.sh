#!/usr/bin/env bash
# day61 ステップ3: 通り道で認証が変わる（pg_hba の peer・scram、MySQL の 'app'@'localhost'）
cd "$(dirname "$0")"
R=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day61-pg-1 -v day61_pgsock:/var/run/postgresql)
HBA=/var/lib/postgresql/data/pg_hba.conf
hba() { docker compose exec -T pg sh -c "cat > $HBA" && docker compose exec -T -u postgres pg pg_ctl reload -s && sleep 1; }
docker compose exec -T pg cp $HBA $HBA.orig
docker compose exec -T -e PGPASSWORD=app pg psql -U app -d lab -h 127.0.0.1 -qc "do \$\$ begin if not exists (select from pg_roles where rolname='postgres') then create role postgres login; end if; end \$\$" 2>&1
printf 'local all all peer\nhost all all 127.0.0.1/32 trust\nhost all all all scram-sha-256\n' | hba
echo "① peer, uid 0 -> app      : $("${R[@]}" alpine:3 /probe pg 'host=/var/run/postgresql user=app dbname=lab' 2>&1 | tr '\n' ' ')"
echo "② peer, uid 999 -> postgres: $("${R[@]}" --user 999 alpine:3 /probe pg 'host=/var/run/postgresql user=postgres dbname=lab' 2>&1)"
echo "   uid 999 の名前（pg 側）: $(docker compose exec -T pg getent passwd 999 | cut -d: -f1) / alpine 側: $(docker run --rm alpine:3 getent passwd 999 || echo なし)"
echo "③ ループバックの接続: trust"
for i in 1 2 3; do "${R[@]}" alpine:3 /probe bench 'host=127.0.0.1 user=app password=app dbname=lab'; done
printf 'local all all trust\nhost all all all scram-sha-256\n' | hba
echo "   scram-sha-256"
for i in 1 2 3; do "${R[@]}" alpine:3 /probe bench 'host=127.0.0.1 user=app password=app dbname=lab'; done
docker compose exec -T pg sh -c "cat $HBA.orig" | hba
M=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day61-mysql-1 -v day61_mysock:/var/run/mysqld alpine:3 /probe mysql)
docker compose exec -T mysql mysql -uroot -proot -e "DROP USER IF EXISTS 'app'@'localhost'; CREATE USER 'app'@'localhost' IDENTIFIED BY 'local'; GRANT SELECT ON performance_schema.threads TO 'app'@'localhost'" 2>&1 | grep -v Warning
echo "④ socket, pw app  : $("${M[@]}" 'app:app@unix(/var/run/mysqld/mysqld.sock)/' 2>&1)"
echo "   socket, pw local: $("${M[@]}" 'app:local@unix(/var/run/mysqld/mysqld.sock)/' 2>&1)"
echo "   tcp,    pw app  : $("${M[@]}" 'app:app@tcp(127.0.0.1:3306)/' 2>&1)"
echo "   tcp,    pw local: $("${M[@]}" 'app:local@tcp(127.0.0.1:3306)/' 2>&1)"
docker compose exec -T mysql mysql -uroot -proot -e "DROP USER 'app'@'localhost'" 2>&1 | grep -v Warning

#!/usr/bin/env bash
# day62 ステップ2: SCRAM の往復を捕まえ、pg_hba を password・md5 に替えて比べる（carol / s3cret-day62、別のコンテナから）
cd "$(dirname "$0")"
HBA=/var/lib/postgresql/data/pg_hba.conf
psqlc() { docker compose exec -T pg psql -U app -d lab -Atqc "$1"; }
psqlc "drop role if exists carol; create role carol login password 's3cret-day62'"
docker compose exec -T pg sh -c "test -f $HBA.orig || cp $HBA $HBA.orig"
hba() { docker compose exec -T pg sh -c "sed 's/^host all all all .*/host all all all $1/' $HBA.orig > $HBA" && docker compose exec -T -u postgres pg pg_ctl reload -s && sleep 1; }
C=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network day62_default alpine:3 /probe simple "host=pg user=carol password=s3cret-day62 dbname=lab sslmode=disable")
show() {
  echo "--- $1: $(./ts.sh $1 | wc -l | tr -d ' ') パケット、s3cret-day62 の出現: $(strings cap/$1.pcap | grep -c 's3cret-day62') 回"
  ./ts.sh $1 -Y pgsql -T fields -e tcp.srcport -e tcp.len -e pgsql.type -e pgsql.authtype -e pgsql.auth.sasl.mech -e pgsql.password -e pgsql.salt -e pgsql.auth.sasl.data | cut -c1-200
}
for m in scram-sha-256 password md5; do hba $m; ./cap.sh step2-$m day62-pg-1 5432 "${C[@]}" >/dev/null; show step2-$m; done
hba scram-sha-256

#!/usr/bin/env bash
# day61 ステップ2: ソケット・ループバック・別のコンテナ・Mac からの速さ（pgx、1000回ずつ）
cd "$(dirname "$0")"
A="user=app password=app dbname=lab"
R=(docker run --rm -v "$PWD/probe/probe-linux:/probe")
for i in 1 2 3; do
echo "--- $i"
echo "socket    : $("${R[@]}" --network container:day61-pg-1 -v day61_pgsock:/var/run/postgresql alpine:3 /probe bench "host=/var/run/postgresql $A")"
echo "loopback  : $("${R[@]}" --network container:day61-pg-1 alpine:3 /probe bench "host=127.0.0.1 $A")"
echo "container : $("${R[@]}" --network day61_default alpine:3 /probe bench "host=pg $A")"
echo "mac       : $(./probe/probe-mac bench "host=127.0.0.1 port=5461 $A")"
done

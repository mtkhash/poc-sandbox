#!/usr/bin/env bash
# day61 ステップ4: TLS と sslmode（本物の PG・偽のサーバー・別の名前・重さ・MySQL）
cd "$(dirname "$0")"
R=(docker run --rm -v "$PWD/probe/probe-linux:/probe" -v "$PWD/certs/ca.crt:/ca.crt:ro" --network day61_default alpine:3 /probe)
A="user=app password=app dbname=lab"
echo "② 本物の pg（ssl=on）"
for m in disable prefer require "verify-full sslrootcert=/ca.crt"; do echo "  $m: $("${R[@]}" pg "host=pg $A sslmode=$m" 2>&1 | tr '\n' ' ')"; done
echo "③ 偽のサーバー"
for m in disable prefer require "verify-ca sslrootcert=/ca.crt" "verify-full sslrootcert=/ca.crt"; do
  echo "  $m: $("${R[@]}" pg "host=fake $A sslmode=$m connect_timeout=3" 2>&1 | tr '\n' ' ' | cut -c1-220)"; done
docker compose logs fake --no-log-prefix | grep -v listening
echo "④ 本物の pg に別の名前 db2"
for m in "verify-ca" "verify-full"; do echo "  $m: $("${R[@]}" pg "host=db2 $A sslmode=$m sslrootcert=/ca.crt" 2>&1 | tr '\n' ' ' | cut -c1-220)"; done
echo "⑤ 重さ（別のコンテナから、SCRAM）"
for i in 1 2 3; do
  echo "  disable : $("${R[@]}" bench "host=pg $A sslmode=disable")"
  echo "  verify-full: $("${R[@]}" bench "host=pg $A sslmode=verify-full sslrootcert=/ca.crt")"
done
echo "⑥ MySQL（go-sql-driver）"
M=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network day61_default alpine:3 /probe mysql)
for t in "" "?tls=true" "?tls=skip-verify" "?tls=preferred"; do echo "  [${t:-既定}]: $("${M[@]}" "app:app@tcp(mysql:3306)/$t" 2>&1)"; done

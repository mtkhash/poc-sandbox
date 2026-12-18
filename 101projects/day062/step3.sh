#!/usr/bin/env bash
# day62 ステップ3: TLS の開始（SSLRequest と direct）。鍵のファイルで中身を戻す
cd "$(dirname "$0")"
D="host=pg user=carol password=s3cret-day62 dbname=lab"
C=(docker run --rm -v "$PWD/probe/probe-linux:/probe" -v "$PWD/cap:/cap" --network day62_default alpine:3 /probe simple)
for n in postgres direct; do
  ./cap.sh step3-$n day62-pg-1 5432 "${C[@]}" "$D sslmode=require sslnegotiation=$n" /cap/step3-$n.keys >/dev/null
  echo "=== sslnegotiation=$n: $(./ts.sh step3-$n | wc -l | tr -d ' ') パケット、carol: $(strings cap/step3-$n.pcap | grep -c carol) 回、select: $(strings cap/step3-$n.pcap | grep -c select) 回"
  echo "--- 鍵なし（平文で見えるもの）"
  ./ts.sh step3-$n -Y "pgsql || tls" -T fields -e tcp.srcport -e tcp.len -e pgsql.type -e pgsql.ssl_response -e tls.handshake.type -e tls.handshake.extensions_server_name -e tls.handshake.extensions_alpn_str -e tls.record.content_type | cut -c1-150
  echo "--- 鍵あり（-o tls.keylog_file）"
  ./ts.sh step3-$n -o tls.keylog_file:/cap/step3-$n.keys -Y pgsql -T fields -e tcp.srcport -e pgsql.type -e pgsql.parameter_value -e pgsql.auth.sasl.mech -e pgsql.query | cut -c1-150
  ./ts.sh step3-$n -o tls.keylog_file:/cap/step3-$n.keys -Y pgsql.auth.sasl.data -T fields -e pgsql.auth.sasl.data | head -1 | xxd -r -p | cut -c1-60; echo
  echo "--- 時刻（最初の SYN から Ok まで）: $(./ts.sh step3-$n -o tls.keylog_file:/cap/step3-$n.keys -Y 'pgsql.authtype==0' -T fields -e frame.time_relative)"
done
# PostgreSQL 17 の既定 ssl_ecdh_curve=prime256v1 だと HelloRetryRequest で1往復増える。17 では X25519 を選べない（ECDH: could not create key）ので、
# ssl_groups の既定が X25519:prime256v1 の 18 と比べる（pg を止め、pg18 に pg の名前を付ける）
if [ "$1" = pg18 ]; then
  docker compose stop pg >/dev/null 2>&1; docker compose --profile pg18 up -d --wait pg18 >/dev/null 2>&1; sleep 2
  docker compose exec -T pg18 psql -U app -d lab -Atqc "create role carol login password 's3cret-day62'" 2>/dev/null
  echo "pg18 の ssl_groups: $(docker compose exec -T pg18 psql -U app -d lab -Atc 'show ssl_groups')"
  for n in postgres direct; do
    ./cap.sh step3-18-$n day62-pg18-1 5432 "${C[@]}" "$D sslmode=require sslnegotiation=$n" >/dev/null
    echo "=== 18, $n: $(./ts.sh step3-18-$n | wc -l | tr -d ' ') パケット、ClientHello $(./ts.sh step3-18-$n -Y tls.handshake.type==1 | wc -l | tr -d ' ') 回、ServerHello の鍵 $(./ts.sh step3-18-$n -Y tls.handshake.type==2 -V | grep -m1 -oE 'Group: [A-Za-z0-9]+ \([0-9]+\)')"
  done
  docker compose --profile pg18 stop pg18 >/dev/null 2>&1; docker compose start pg >/dev/null 2>&1
fi

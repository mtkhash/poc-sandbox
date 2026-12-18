#!/usr/bin/env bash
# day62 ステップ5: MySQL のハンドシェイクと caching_sha2_password（dave / s3cret-my62）。覚えを消してから平文で2本、TLS で1本
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe" -v "$PWD/cap:/cap" --network container:day62-mysql-1 alpine:3 /probe myconn)
root() { docker compose exec -T mysql mysql -uroot -proot -e "$1" 2>&1 | grep -v Warning; }
root "DROP USER IF EXISTS dave; CREATE USER dave IDENTIFIED BY 's3cret-my62'"
D="dave:s3cret-my62@tcp(127.0.0.1:3306)/"
F=(-T fields -e frame.time_relative -e tcp.srcport -e tcp.len -e mysql.version -e mysql.auth_plugin -e mysql.salt -e mysql.salt2 -e mysql.user -e mysql.hf_mysql_sha2_auth.name -e mysql.hf_mysql_sha2_response -e mysql.response_code -e tls.handshake.type)
show() { local n=$1; shift; echo "=== $n: 中身のあるパケット $(./ts.sh $n -Y 'tcp.len>0' | wc -l | tr -d ' ')、s3cret-my62: $(strings cap/$n.pcap | grep -c s3cret-my62) 回"; ./ts.sh $n "$@" -Y 'tcp.len>0' "${F[@]}" | cut -c1-160; }
root "FLUSH PRIVILEGES"
./cap.sh step5-plain1 day62-mysql-1 3306 "${P[@]}" "$D" >/dev/null; show step5-plain1
./cap.sh step5-plain2 day62-mysql-1 3306 "${P[@]}" "$D" >/dev/null; show step5-plain2
root "FLUSH PRIVILEGES"
./cap.sh step5-tls day62-mysql-1 3306 "${P[@]}" "$D?tls=kl" /cap/step5-tls.keys >/dev/null; show step5-tls
echo "--- 鍵で戻すと"; show step5-tls -o tls.keylog_file:/cap/step5-tls.keys
./ts.sh step5-tls -o tls.keylog_file:/cap/step5-tls.keys -x | grep -A1 "s3cret-m" | head -3

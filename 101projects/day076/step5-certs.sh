#!/bin/sh
# day76 ステップ5: mTLS の手元の証明書を作る。出力は day076/certs/（gitignore）
#   ca.*         手元の CA（Go が「この CA が出した証明書なら BFF」と信じる元）
#   server.*     Go の TLS の口（SAN: api・api2・lb・localhost・127.0.0.1）
#   client.*     BFF のクライアント証明書（CN=sns-web）
#   lb-client.*  中継（nginx）が張り直す時の証明書（CN=lb。同じ CA）
#   fake-ca.*・fake-client.*  別の CA が出した、CN=sns-web の偽物
set -eu
d=$(cd "$(dirname "$0")" && pwd)/certs
mkdir -p "$d" && cd "$d"
ca() { openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 30 -subj "/CN=$2" -keyout "$1.key" -out "$1.crt" 2>/dev/null; }
leaf() { # 名前 CA CN 用途 SAN
  openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj "/CN=$3" -keyout "$1.key" -out "$1.csr" 2>/dev/null
  printf 'extendedKeyUsage=%s\n%s' "$4" "${5:+subjectAltName=$5}" > "$1.ext"
  openssl x509 -req -in "$1.csr" -CA "$2.crt" -CAkey "$2.key" -CAcreateserial -days 30 -extfile "$1.ext" -out "$1.crt" 2>/dev/null
  rm -f "$1.csr" "$1.ext"
}
ca ca "sns-local-ca"
ca fake-ca "fake-ca"
leaf server ca api serverAuth "DNS:api,DNS:api2,DNS:lb,DNS:localhost,IP:127.0.0.1"
leaf client ca sns-web clientAuth "DNS:sns-web"
leaf lb-client ca lb clientAuth "DNS:lb"
leaf fake-client fake-ca sns-web clientAuth "DNS:sns-web"
chmod 644 ./*.key # コンテナの中の別の uid（65532・nonroot）から読めるように。手元だけの使い捨て
ls "$d"

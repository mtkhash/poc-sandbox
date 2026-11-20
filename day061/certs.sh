#!/usr/bin/env bash
# day61 ステップ4: 手元の CA と pg の証明書、偽のサーバーの自己署名（名前は同じ pg、CA が違う）を作る
set -e; cd "$(dirname "$0")"; mkdir -p certs; cd certs
k=(-newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes)
openssl req -x509 "${k[@]}" -days 30 -subj "/CN=day61 lab CA" -keyout ca.key -out ca.crt
openssl req "${k[@]}" -subj "/CN=pg" -keyout server.key -out server.csr
openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -days 30 -extfile <(printf 'subjectAltName=DNS:pg') -out server.crt
openssl req -x509 "${k[@]}" -days 30 -subj "/CN=pg" -addext "subjectAltName=DNS:pg" -keyout fake.key -out fake.crt

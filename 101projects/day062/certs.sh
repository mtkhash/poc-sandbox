#!/usr/bin/env bash
# day62 ステップ3: 手元の CA と pg の証明書を作る（day61 と同じ）
set -e; cd "$(dirname "$0")"; mkdir -p certs; cd certs
k=(-newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes)
openssl req -x509 "${k[@]}" -days 30 -subj "/CN=day62 lab CA" -keyout ca.key -out ca.crt 2>/dev/null
openssl req "${k[@]}" -subj "/CN=pg" -keyout server.key -out server.csr 2>/dev/null
openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -days 30 -extfile <(printf 'subjectAltName=DNS:pg') -out server.crt 2>/dev/null

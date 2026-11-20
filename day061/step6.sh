#!/usr/bin/env bash
# day61 ステップ6: Cloud SQL に直に（承認済みネットワーク・ssl_mode・CA）と、Auth Proxy・IAM 認証で繋ぐ。Mac から
cd "$(dirname "$0")"
I=day61-pg; CONN="$(gcloud config get project 2>/dev/null):asia-northeast1:$I"
IP=$(gcloud sql instances describe $I --format='value(ipAddresses[0].ipAddress)')
MYIP=$(curl -s https://api.ipify.org)
PW=$(cat certs/.rootpw); P=./probe/probe-mac
A="user=postgres password=$PW dbname=postgres connect_timeout=5"
red() { sed -e "s/$IP/<IP>/g" -e "s/${MYIP:-x}/<MYIP>/g" -e 's/[A-Za-z0-9._-]*@gmail\.com/<me>/g'; }
echo "① 承認済みネットワークなし: $( { time $P pg "host=$IP $A sslmode=require"; } 2>&1 | tr '\n' ' ' | red)"

gcloud sql instances patch $I --authorized-networks="$MYIP/32" --quiet >/dev/null 2>&1
gcloud sql instances describe $I --format='value(serverCaCert.cert)' > certs/cloudsql-ca.pem
echo "   CA の名前: $(openssl x509 -in certs/cloudsql-ca.pem -noout -subject)"
for m in disable require "verify-ca sslrootcert=certs/cloudsql-ca.pem" "verify-full sslrootcert=certs/cloudsql-ca.pem"; do
  echo "① $m: $($P pg "host=$IP $A sslmode=$m" 2>&1 | tr '\n' ' ' | red | cut -c1-230)"; done
echo "   サーバーの証明書: $(openssl s_client -starttls postgres -connect $IP:5432 </dev/null 2>/dev/null | openssl x509 -noout -subject -ext subjectAltName 2>/dev/null | tr '\n' ' ' | red)"
echo "① 直（verify-ca）の速さ"
N=100 $P bench "host=$IP $A sslmode=verify-ca sslrootcert=certs/cloudsql-ca.pem"
cloud-sql-proxy "$CONN" --port 5462 >/tmp/day61-proxy.log 2>&1 & PX=$!
cloud-sql-proxy "$CONN" --port 5463 --auto-iam-authn >/tmp/day61-proxy-iam.log 2>&1 & PX2=$!
sleep 2
B="host=127.0.0.1 port=5462 $A sslmode=disable"
echo "② proxy 越し、1本目: $( { time $P pg "$B"; } 2>&1 | tr '\n' ' ')"
echo "   2本目: $( { time $P pg "$B"; } 2>&1 | tr '\n' ' ')"
echo "② proxy 越しの速さ"
N=100 $P bench "$B"
ME=$(gcloud config get account 2>/dev/null)
gcloud sql users create "$ME" --instance=$I --type=cloud_iam_user >/dev/null 2>&1
T="host=$IP user=$ME dbname=postgres sslmode=verify-ca sslrootcert=certs/cloudsql-ca.pem connect_timeout=5"
echo "③ IAM、正しいトークン: $($P pg "$T password=$(gcloud sql generate-login-token 2>/dev/null)" 2>&1 | tr '\n' ' ' | red)"
echo "   でたらめのトークン: $($P pg "$T password=ya29.garbage" 2>&1 | tr '\n' ' ' | red | cut -c1-200)"
echo "   proxy の --auto-iam-authn（パスワードなし）: $($P pg "host=127.0.0.1 port=5463 user=$ME dbname=postgres sslmode=disable" 2>&1 | tr '\n' ' ' | red)"
kill $PX $PX2

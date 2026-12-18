#!/bin/sh
# day84 ステップ4: wp-login.php と xmlrpc.php を 10 連打して、何回 503（limit_req）になるか比べる
url="$1"; method="${2:-POST}"; body="${3:-}"
codes=""
for i in $(seq 1 10); do
  c=$(curl -s -o /dev/null -w '%{http_code}' -X "$method" ${body:+--data "$body"} -H 'Content-Type: text/xml' "$url")
  codes="$codes $c"
done
echo "$url: $codes"

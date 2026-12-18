#!/bin/bash
# day27 ステップ3: 本文の上限（413）と、API キーごとの回数の制限（429）を確かめる。既定の V1_RATE_PER_SEC=5・V1_BURST=20 で
set -u
API=${API:-http://127.0.0.1:8101}
TMP=$(mktemp -d); trap 'rm -rf $TMP' EXIT
n=$RANDOM
j() { curl -s -H 'content-type: application/json' "$@"; }
mem() { docker stats --no-stream --format '{{.MemUsage}}' sns-api-1 | cut -d/ -f1; }
j -XPOST $API/users -d "{\"name\":\"lim$n\",\"password\":\"password123\",\"displayName\":\"x\"}" >/dev/null
A=$(j -XPOST $API/tokens -d "{\"name\":\"lim$n\",\"password\":\"password123\"}" | jq -r .accessToken)
key() { j -XPOST $API/me/api-keys -H "authorization: Bearer $A" -d "{\"name\":\"$1\",\"scopes\":[\"read\",\"write\"]}" | jq -r .key; }
K1=$(key 一つ目); K2=$(key 二つ目); K3=$(key 大きさ)

echo "== 本文の大きさ（read+write のキーで POST /v1/posts。Go のメモリは $(mem)）"
for mb in 1 10 100; do
  python3 -c "import sys; sys.stdout.write('{\"body\":\"' + 'a'*($mb<<20) + '\"}')" > $TMP/b.json
  printf '%4s MB Content-Length あり: %s\n' $mb "$(curl -s -o /dev/null -w '%{http_code} %{time_total}s' -XPOST $API/v1/posts -H "authorization: Bearer $K3" -H 'content-type: application/json' --data-binary @$TMP/b.json) $(mem)"
done
printf '%4s MB chunked（長さなし）:   %s\n' 100 "$(curl -s -o $TMP/o -w '%{http_code} %{time_total}s' -XPOST $API/v1/posts -H "authorization: Bearer $K3" -H 'content-type: application/json' -H 'Transfer-Encoding: chunked' --data-binary @$TMP/b.json) $(jq -r .detail $TMP/o) $(mem)"
printf '%4s MB 内部 /posts（JWT）:    %s\n' 100 "$(curl -s -o /dev/null -w '%{http_code}' -XPOST $API/posts -H "authorization: Bearer $A" -H 'content-type: application/json' --data-binary @$TMP/b.json)"
printf '%-30s %s\n' "limit=1000（一度に頼む量）" "$(j "$API/v1/timeline?limit=1000" -H "authorization: Bearer $K3" | jq -c '.errors[0] | {field,message}')"

echo
echo "== 回数（一つ目のキーで GET /v1/me を続けて30回）"
for i in $(seq 1 30); do
  curl -s -o $TMP/body -D $TMP/h -w '%{http_code}' $API/v1/me -H "authorization: Bearer $K1" > $TMP/c
  c=$(cat $TMP/c); echo "$c" >> $TMP/codes
  if [ "$c" = 429 ] && [ ! -f $TMP/first429 ]; then
    printf '  %2d回目 %s %s %s\n' $i $c "$(grep -iE '^(ratelimit|retry-after):' $TMP/h | tr -d '\r' | paste -sd' ' -)" "$(jq -r .detail $TMP/body)"; touch $TMP/first429
  elif [ $i -eq 1 ] || [ $i -eq 20 ]; then
    printf '  %2d回目 %s %s\n' $i $c "$(grep -iE '^(ratelimit|ratelimit-policy|retry-after):' $TMP/h | tr -d '\r' | paste -sd' ' -)"
  fi
done
echo "  30回の内訳: $(sort $TMP/codes | uniq -c | xargs)"
printf '  %s\n' "二つ目のキーはすぐ: $(curl -s -o /dev/null -w '%{http_code}' $API/v1/me -H "authorization: Bearer $K2")"
printf '  %s\n' "同じ人の JWT で内部の /me: $(curl -s -o /dev/null -w '%{http_code}' $API/me -H "authorization: Bearer $A")"
sleep 1
printf '  %s\n' "1秒待って一つ目: $(for i in 1 2 3 4 5 6 7; do curl -s -o /dev/null -w '%{http_code} ' $API/v1/me -H "authorization: Bearer $K1"; done)"
sleep 4
rm -f $TMP/codes; for i in $(seq 1 25); do curl -s -o /dev/null -w '%{http_code}\n' $API/v1/me -H "authorization: Bearer $K1" >> $TMP/codes; done
echo "  5秒待ってから25回: $(sort $TMP/codes | uniq -c | xargs)"

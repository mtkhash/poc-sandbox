#!/bin/bash
# day27 ステップ4: 凍結した v1 と最新の v2 を並べる。同じ投稿が版ごとの形で返るか、終わりの知らせ、limit の上限、回数のバケツ
set -u
API=${API:-http://127.0.0.1:8101}
TMP=$(mktemp -d); trap 'rm -rf $TMP' EXIT
n=$RANDOM
j() { curl -s -H 'content-type: application/json' "$@"; }
show() { printf '%-44s %s\n' "$1" "$2"; }
j -XPOST $API/users -d "{\"name\":\"ver$n\",\"password\":\"password123\",\"displayName\":\"x\"}" >/dev/null
A=$(j -XPOST $API/tokens -d "{\"name\":\"ver$n\",\"password\":\"password123\"}" | jq -r .accessToken)
K=$(j -XPOST $API/me/api-keys -H "authorization: Bearer $A" -d '{"name":"版","scopes":["read","write"]}' | jq -r .key)
ID=$(j -XPOST $API/v2/posts -H "authorization: Bearer $K" -d '{"body":"版の確かめ"}' | jq -r .id)
j -XPUT $API/v2/posts/$ID/like -H "authorization: Bearer $K" >/dev/null

echo "== 同じ投稿を2つの版で"
show "GET /v1/posts/{id}" "$(j $API/v1/posts/$ID -H "authorization: Bearer $K" | jq -c 'del(.id,.createdAt,.author)')"
show "GET /v2/posts/{id}" "$(j $API/v2/posts/$ID -H "authorization: Bearer $K" | jq -c 'del(.id,.createdAt,.author)')"
show "GET /v1/timeline の items[0]" "$(j "$API/v1/timeline?limit=1" -H "authorization: Bearer $K" | jq -c '.items[0] | keys')"
show "POST /v1/posts の応答" "$(j -XPOST $API/v1/posts -H "authorization: Bearer $K" -d '{"body":"v1 から"}' | jq -c 'keys')"
show "内部の /posts/{id}（BFF。最新の形）" "$(j $API/posts/$ID -H "authorization: Bearer $A" | jq -c '.likes')"

echo "== 終わりの知らせ"
for v in v1 v2; do
  curl -s -o /dev/null -D $TMP/h $API/$v/me -H "authorization: Bearer $K"
  echo "  $v: $(grep -iE '^(deprecation|sunset|link):' $TMP/h | tr -d '\r' | paste -sd' ' -)"
done

echo "== limit の上限（v1 は 100、v2 は 50）"
for i in $(seq 1 60); do j -XPOST $API/posts -H "authorization: Bearer $A" -d "{\"body\":\"埋め $i\"}" >/dev/null; done
show "/v1/timeline?limit=100" "$(j "$API/v1/timeline?limit=100" -H "authorization: Bearer $K" | jq -c '{n: (.items|length)}')"
show "/v2/timeline?limit=100" "$(j "$API/v2/timeline?limit=100" -H "authorization: Bearer $K" | jq -c '.errors[0] | {field,message}')"
show "内部 /timeline?limit=100（BFF）" "$(j "$API/timeline?limit=100" -H "authorization: Bearer $A" | jq -c '.errors[0] | {field,message}')"

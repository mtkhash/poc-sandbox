#!/bin/bash
# day27 ステップ2: 内部の入口（/、BFF が JWT で呼ぶ）と外向けの入口（/v1、API キー）を並べて確かめる。何度でも流せるように、毎回違う名前で登録する
set -u
API=${API:-http://127.0.0.1:8101}
n=$RANDOM
j() { curl -s -H 'content-type: application/json' "$@"; }
st() { curl -s -o /dev/null -w '%{http_code}' -H 'content-type: application/json' "$@"; }
# 状態コードと Problem の detail
pd() { local out; out=$(curl -s -w '\n%{http_code}' -H 'content-type: application/json' "$@"); echo "$(tail -1 <<<"$out") $(sed '$d' <<<"$out" | jq -r '.detail // ""' 2>/dev/null)"; }
show() { printf '%-58s %s\n' "$1" "$2"; }

for u in a$n b$n; do j -XPOST $API/users -d "{\"name\":\"$u\",\"password\":\"password123\",\"displayName\":\"$u\"}" >/dev/null; done
login() { j -XPOST $API/tokens -d "{\"name\":\"$1\",\"password\":\"password123\"}" | jq -r .accessToken; }
A=$(login a$n); B=$(login b$n)
j -XPATCH $API/me -H "authorization: Bearer $B" -d '{"isPrivate":true}' >/dev/null
j -XPOST $API/posts -H "authorization: Bearer $B" -d '{"body":"鍵の中"}' >/dev/null
j -XPUT $API/users/b$n/follow -H "authorization: Bearer $A" >/dev/null     # 承認待ち
for i in 1 2 3; do j -XPOST $API/posts -H "authorization: Bearer $A" -d "{\"body\":\"投稿 $i\"}" >/dev/null; done
key() { j -XPOST $API/me/api-keys -H "authorization: Bearer $A" -d "{\"name\":\"$1\",\"scopes\":$2}" | jq -r .key; }
R=$(key 読む '["read"]'); W=$(key 書く '["read","write"]')

echo "== 同じデータを2つの入口から"
I=$(j "$API/timeline?limit=2" -H "authorization: Bearer $A"); O=$(j "$API/v1/timeline?limit=2" -H "authorization: Bearer $R")
show "内部 /timeline（JWT）と /v1/timeline（キー）の本文が同じ" "$([ "$I" = "$O" ] && echo 同じ || echo 違う)（$(jq -c '[.items[].body]' <<<"$O")）"
NC=$(jq -r .nextCursor <<<"$O")
show "/v1 の nextCursor で次のページ" "$(j "$API/v1/timeline?limit=2&cursor=$NC" -H "authorization: Bearer $R" | jq -c '[.items[].body]')"
show "/v1/users/b$n/posts（鍵・承認待ち）" "$(pd "$API/v1/users/b$n/posts" -H "authorization: Bearer $R")"
show "/v1/posts に read のキーで投稿" "$(pd -XPOST $API/v1/posts -H "authorization: Bearer $R" -d '{"body":"x"}')"
show "/v1/posts に read+write のキーで投稿" "$(st -XPOST $API/v1/posts -H "authorization: Bearer $W" -d '{"body":"v1 から"}')"

echo "== 外に出していない操作（/v1 の仕様にない）"
show "/v1/parts/timeline" "$(pd "$API/v1/parts/timeline" -H "authorization: Bearer $R")"
show "POST /v1/tokens（パスワードでログイン）" "$(pd -XPOST $API/v1/tokens -d "{\"name\":\"a$n\",\"password\":\"password123\"}")"
show "POST /v1/users（登録）" "$(pd -XPOST $API/v1/users -d '{"name":"x","password":"password123","displayName":"x"}')"
show "GET /v1/me/api-keys（キーの一覧）" "$(pd "$API/v1/me/api-keys" -H "authorization: Bearer $W")"

echo "== 印と入口の組み合わせ"
show "/v1/me に JWT" "$(pd "$API/v1/me" -H "authorization: Bearer $A")"
show "/v1/me に印なし" "$(pd "$API/v1/me")"
show "/v1/users/a$n に印なし（内部では印なしで読める操作）" "$(pd "$API/v1/users/a$n")"
show "内部 /me に API キー" "$(pd "$API/me" -H "authorization: Bearer $R")"
show "内部 /me に JWT" "$(st "$API/me" -H "authorization: Bearer $A")"

#!/bin/bash
# day27 ステップ1: API キーの発行・範囲・取り消しを、Go に直接 curl で確かめる（DB は作り直した直後を想定）
#   alice が API キーを2つ発行し（read だけ・read と write）、鍵アカウントの bob の投稿・書き込み・取り消しを試す
set -u
API=${API:-http://127.0.0.1:8101}
j() { curl -s -H 'content-type: application/json' "$@"; }
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
show() { printf '%-52s %s\n' "$1" "$2"; }

for u in alice bob; do j -XPOST $API/users -d "{\"name\":\"$u\",\"password\":\"password123\",\"displayName\":\"$u\"}" >/dev/null; done
login() { j -XPOST $API/tokens -d "{\"name\":\"$1\",\"password\":\"password123\"}"; }
A=$(login alice | jq -r .accessToken); B=$(login bob | jq -r .accessToken)
j -XPATCH $API/me -H "authorization: Bearer $B" -d '{"isPrivate":true}' >/dev/null
j -XPOST $API/posts -H "authorization: Bearer $B" -d '{"body":"bob の鍵の中"}' >/dev/null

R=$(j -XPOST $API/me/api-keys -H "authorization: Bearer $A" -d '{"name":"読むだけ","scopes":["read"]}')
RW=$(j -XPOST $API/me/api-keys -H "authorization: Bearer $A" -d '{"name":"投稿のボット","scopes":["write","read"]}')
RK=$(jq -r .key <<<"$R"); RWK=$(jq -r .key <<<"$RW"); RID=$(jq -r .id <<<"$R")
echo "発行した read のキー: ${RK:0:12}…（${#RK}文字） 応答: $(jq -c '{prefix,scopes,lastUsedAt}' <<<"$R")"
echo "発行した read+write : $(jq -c '{prefix,scopes}' <<<"$RW")"
echo

show "read のキーで GET /me" "$(code $API/me -H "authorization: Bearer $RK")"
show "read のキーで GET /timeline" "$(code $API/timeline -H "authorization: Bearer $RK")"
show "read のキーで POST /posts" "$(j -XPOST $API/posts -H "authorization: Bearer $RK" -d '{"body":"x"}' -D - -o /dev/null | grep -iE '^HTTP|^www-auth' | tr -d '\r' | paste -sd' ' -)"
show "read+write のキーで POST /posts" "$(code -XPOST $API/posts -H "authorization: Bearer $RWK" -H 'content-type: application/json' -d '{"body":"ボットから"}')"
show "read+write のキーで POST /me/api-keys（キーを増やす）" "$(j -XPOST $API/me/api-keys -H "authorization: Bearer $RWK" -d '{"name":"増やす","scopes":["write"]}' | jq -r '"\(.status) \(.detail)"')"
show "read のキーで bob（鍵・未承認）の投稿の一覧" "$(code $API/users/bob/posts -H "authorization: Bearer $RK")"
show "bob の JWT で alice のキーを取り消す" "$(code -XDELETE $API/me/api-keys/$RID -H "authorization: Bearer $B")"
show "でたらめなキー sns_xxx" "$(code $API/me -H 'authorization: Bearer sns_xxx')"
echo
echo "alice の一覧（JWT）: $(j $API/me/api-keys -H "authorization: Bearer $A" | jq -c '[.[] | {name,prefix,lastUsed:(.lastUsedAt!=null),key}]')"
echo

# 取り消しがすぐ効くか: API キーと、ログアウトした後の JWT を比べる
AT=$(login alice); AA=$(jq -r .accessToken <<<"$AT")
j -XPOST $API/tokens/revoke -d "{\"refreshToken\":\"$(jq -r .refreshToken <<<"$AT")\"}" >/dev/null
show "ログアウトした後のアクセストークンで GET /me" "$(code $API/me -H "authorization: Bearer $AA")（期限まで使える）"
show "取り消す（alice の JWT で DELETE）" "$(code -XDELETE $API/me/api-keys/$RID -H "authorization: Bearer $A")"
show "取り消した直後に、そのキーで GET /me" "$(code $API/me -H "authorization: Bearer $RK")"

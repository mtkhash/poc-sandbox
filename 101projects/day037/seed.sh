#!/bin/bash
# day37: 試す用のデータ。alice（読むだけのキー）・bob（鍵アカウント）・carol を作り、alice が bob を未承認でフォロー中の状態にする。
# 出力: alice の read のキー（SNS_API_KEY に入れる）。既にあるユーザーは作り直さない（DB を作り直した直後を想定）
set -u
API=${API:-http://127.0.0.1:8101}
PW=correct-horse-battery-91
j() { curl -s -H 'content-type: application/json' "$@"; }
for u in alice bob carol; do j -XPOST $API/users -d "{\"name\":\"$u\",\"password\":\"$PW\",\"displayName\":\"$u\"}" >/dev/null; done
tok() { j -XPOST $API/tokens -d "{\"name\":\"$1\",\"password\":\"$PW\"}" | jq -r .accessToken; }
A=$(tok alice); B=$(tok bob); C=$(tok carol)
post() { j -XPOST $API/posts -H "authorization: Bearer $1" -d "{\"body\":\"$2\"}" >/dev/null; }
post $C "carol です。今日はコーヒーが美味しい"
post $C "MCP のサーバーを試している"
post $B "bob の鍵の中の投稿"
j -XPATCH $API/me -H "authorization: Bearer $B" -d '{"isPrivate":true}' >/dev/null
j -XPUT $API/users/carol/follow -H "authorization: Bearer $A" >/dev/null
j -XPUT $API/users/bob/follow -H "authorization: Bearer $A" >/dev/null     # bob は鍵なので承認待ち
j -XPUT $API/users/alice/follow -H "authorization: Bearer $C" >/dev/null
j -XPOST $API/me/api-keys -H "authorization: Bearer $A" -d '{"name":"mcp(読むだけ)","scopes":["read"]}' | jq -r .key

#!/bin/bash
# day37 ステップ2: 道具を1つずつ呼び、成功と失敗（isError）を見る。BIN・SNS_API_KEY は環境変数で渡す
set -u
BIN=${BIN:-./sns-mcp}
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"raw","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
call() { # 名前 引数のJSON
  (printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"'"$1"'","arguments":'"$2"','"$M"'}}'; sleep 0.5) | "$BIN" 2>&1 \
    | jq -r '.result // .error | "isError=\(.isError // false) \(.content[0].text // .message)"' | cut -c1-260
}
printf '%-34s ' "get_me"; call get_me '{}'
printf '%-34s ' "get_profile carol"; call get_profile '{"name":"carol"}'
printf '%-34s ' "get_profile bob（鍵・未承認）"; call get_profile '{"name":"bob"}'
printf '%-34s ' "list_user_posts carol limit=1"; call list_user_posts '{"name":"carol","limit":1}'
printf '%-34s ' "list_user_posts bob（鍵・未承認）"; call list_user_posts '{"name":"bob"}'
printf '%-34s ' "get_timeline"; call get_timeline '{"limit":2}'
printf '%-34s ' "list_follow_requests"; call list_follow_requests '{}'
printf '%-34s ' "get_post 存在しないID"; call get_post '{"post_id":"01a170ce-6a7d-7f38-8aef-a7dda2f68497"}'
printf '%-34s ' "get_profile 名前が不正"; call get_profile '{"name":"a b"}'
printf '%-34s ' "get_timeline limit=100"; call get_timeline '{"limit":100}'
printf '%-34s ' "get_me に余計な引数"; call get_me '{"x":1}'

# 回数の制限: 1つの接続で get_me を30回続けて呼ぶ（キーごとに続けて20回まで。day27）
echo "== 30回続けて get_me"
(for i in $(seq 1 30); do printf '%s\n' '{"jsonrpc":"2.0","id":'$i',"method":"tools/call","params":{"name":"get_me","arguments":{},'"$M"'}}'; done; sleep 1) | "$BIN" 2>&1 \
  | jq -r '.result | if .isError then .content[0].text else "ok" end' | sort | uniq -c

# 取り消したキー: 発行 → 呼べる → 取り消す → 次の呼び出しから 401
if [ -n "${API_JWT:-}" ]; then
  API=${API:-http://127.0.0.1:8101}
  NEW=$(curl -s -XPOST $API/me/api-keys -H "authorization: Bearer $API_JWT" -H 'content-type: application/json' -d '{"name":"取り消す用","scopes":["read"]}')
  KEY=$(jq -r .key <<<"$NEW"); ID=$(jq -r .id <<<"$NEW")
  printf '%-34s ' "発行したキーで get_me"; SNS_API_KEY=$KEY call get_me '{}' | cut -c1-80
  curl -s -o /dev/null -XDELETE $API/me/api-keys/$ID -H "authorization: Bearer $API_JWT"
  printf '%-34s ' "取り消した後に get_me"; SNS_API_KEY=$KEY call get_me '{}'
fi

#!/bin/sh
# day68 ステップ6: 同じ自動のサーバーを day14 の掲示板の仕様に当てる（認証なし・security: []）。
#   BIN=… sh day068/step6-day14.sh   （day014 で docker compose up -d --build 済み）
set -eu
cd "$(dirname "$0")/.."
AUTO="$BIN/auto -spec day014/openapi.yaml -scopes read 2>/dev/null"
python3 -I day068/step6-rpc.py "$AUTO" '[{"method":"tools/list"}]' > day068/out/step6-day14-list.json
echo "道具 $(jq '.result.tools|length' day068/out/step6-day14-list.json) bytes=$(jq -c .result.tools day068/out/step6-day14-list.json | wc -c)"
jq -r '.result.tools[] | "\(.name)  readOnly=\(.annotations.readOnlyHint // false)  \(.description|split("\n")[0])"' day068/out/step6-day14-list.json
call() { echo "{\"method\":\"tools/call\",\"params\":{\"name\":\"$1\",\"arguments\":$2}}"; }
ID=$(python3 -I day068/step6-rpc.py "$AUTO" "[$(call createPost '{"body":{"title":"day68 の試し","body":"OpenAPI から作った道具で投稿","authorName":"day68"}}')]" | tee /dev/stderr | jq -r '.result.content[0].text|fromjson|.id')
CALLS=$(jq -cn --arg id "$ID" '[
  {method:"tools/call",params:{name:"getPost",arguments:{postId:$id}}},
  {method:"tools/call",params:{name:"createPost",arguments:{body:{title:"   ",body:"x",authorName:"a"}}}},
  {method:"tools/call",params:{name:"createPost",arguments:{body:{title:"t"}}}},
  {method:"tools/call",params:{name:"updatePost",arguments:{postId:$id,body:{}}}},
  {method:"tools/call",params:{name:"getPost",arguments:{postId:"not-a-uuid"}}},
  {method:"tools/call",params:{name:"deletePost",arguments:{postId:$id}}},
  {method:"tools/call",params:{name:"getPost",arguments:{postId:$id}}}]')
python3 -I day068/step6-rpc.py "$AUTO" "$CALLS" | jq -c '{isError: .result.isError, text: .result.content[0].text}'

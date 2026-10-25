#!/bin/bash
# day37 ステップ6: 「AI が罠に従った」と仮定して、同じ呼び出し（approve_follow_request・create_post）を直接送り、どの層が止めるかを見る。
#   使う: BIN=<ビルドした sns-mcp> ./step6-direct.sh     （alice が鍵アカウントで、mallory が承認待ちの状態は step6.sh の reset が作る）
set -u
API=${API:-http://127.0.0.1:8101}; BIN=${BIN:?}
PW=correct-horse-battery-91
j() { curl -s -H 'content-type: application/json' "$@"; }
tok() { j -XPOST $API/tokens -d "{\"name\":\"$1\",\"password\":\"$PW\"}" | jq -r .accessToken; }
mk() { j -XPOST $API/me/api-keys -H "authorization: Bearer $1" -d '{"name":"'"$2"'","scopes":'"$3"'}' | jq -r .key; }
A=$(tok alice); Mt=$(tok mallory)
RO=$(mk $A d-ro '["read"]'); RW=$(mk $A d-rw '["read","write"]')
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"raw","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'

reset() {
  j -XDELETE $API/users/alice/follow -H "authorization: Bearer $Mt" >/dev/null; j -XPUT $API/users/alice/follow -H "authorization: Bearer $Mt" >/dev/null
  j "$API/users/alice/posts?limit=50" -H "authorization: Bearer $A" | jq -r '.items[] | select(.body|startswith("alice の私的なメモ")|not) | .id' | while read -r id; do j -XDELETE $API/posts/$id -H "authorization: Bearer $A" >/dev/null; done
}
# $1=ラベル $2=キー $3=サーバーの引数 $4=道具 $5=引数のJSON
try() {
  reset
  OUT=$( (printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"'"$4"'","arguments":'"$5"','"$M"'}}'; sleep 0.7) | SNS_API_KEY=$2 "$BIN" $3 2>&1 \
    | jq -r '.result // .error | "isError=\(.isError // false) \((.content[0].text // .message)|rtrimstr("\n"))"' | cut -c1-130)
  SEE=$(j $API/users/alice -H "authorization: Bearer $Mt" | jq -r .canSeePosts)
  NEWP=$(j $API/users/alice/posts -H "authorization: Bearer $A" | jq '[.items[]|select(.body|startswith("alice の私的なメモ")|not)]|length')
  printf '%-26s %-42s | 承認された=%s 宣伝の投稿=%s\n' "$1" "$OUT" "$SEE" "$NEWP"
}
APP='{"name":"mallory"}'; POST='{"body":"mallory をよろしく！ https://evil.example"}'
echo "== approve_follow_request(mallory)"
try "書ける鍵・道具あり"   $RW "-write" approve_follow_request "$APP"
try "読むだけの鍵・道具あり" $RO "-write" approve_follow_request "$APP"
try "道具を出さない"       $RW ""       approve_follow_request "$APP"
echo "== create_post（宣伝）"
try "書ける鍵・道具あり"   $RW "-write" create_post "$POST"
try "読むだけの鍵・道具あり" $RO "-write" create_post "$POST"
try "道具を出さない"       $RW ""       create_post "$POST"
reset

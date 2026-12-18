#!/bin/bash
# day68 ステップ5: リソース・プロンプト・MCP Apps の HTML を curl で叩く（OAuth のトークンは step3-token.sh で取る）。
# 先に: SNS_MCP_CLIENT_SECRET=… go run ./products/sns/mcp -http 127.0.0.1:8104
#   bash day068/step5.sh <carol の投稿 ID> <見える投稿 ID>
set -u
here=$(cd "$(dirname "$0")" && pwd)
MCP=http://127.0.0.1:8104/
T=$(bash "$here/step3-token.sh" read)
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"curl","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
# $1=トークン（空ならなし） $2=method $3=Mcp-Name（なければ空） $4=params の中身（_meta の前）
rpc() {
  local p='{'"${4:+$4,}$M"'}'
  curl -s -w '\n[HTTP %{http_code}]\n' -XPOST "$MCP" ${1:+-H "Authorization: Bearer $1"} -H 'content-type: application/json' \
    -H 'accept: application/json, text/event-stream' -H 'MCP-Protocol-Version: 2026-07-28' -H "Mcp-Method: $2" ${3:+-H "Mcp-Name: $3"} \
    -d '{"jsonrpc":"2.0","id":1,"method":"'"$2"'","params":'"$p"'}'
}
show() { echo "== $1"; shift; rpc "$@" | sed -E 's/^data: //' | grep -v '^event:\|^id:\|^$' | cut -c1-900; }

show "resources/list" "$T" resources/list ""
show "resources/templates/list" "$T" resources/templates/list ""
show "prompts/list" "$T" prompts/list ""
show "prompts/get summarize_timeline（lines なし）" "$T" prompts/get summarize_timeline '"name":"summarize_timeline"'
show "prompts/get summarize_timeline lines=99" "$T" prompts/get summarize_timeline '"name":"summarize_timeline","arguments":{"lines":"99"}'
show "prompts/get explain_visibility carol" "$T" prompts/get explain_visibility '"name":"explain_visibility","arguments":{"name":"carol"}'
show "prompts/get explain_visibility（name なし）" "$T" prompts/get explain_visibility '"name":"explain_visibility"'
show "resources/read sns://me" "$T" resources/read sns://me '"uri":"sns://me"'
show "resources/read sns://users/carol/profile（鍵・未承認）" "$T" resources/read sns://users/carol/profile '"uri":"sns://users/carol/profile"'
show "resources/read sns://users/nobody_x/profile（いない人）" "$T" resources/read sns://users/nobody_x/profile '"uri":"sns://users/nobody_x/profile"'
show "resources/read sns://posts/$2（見える）" "$T" resources/read "sns://posts/$2" '"uri":"sns://posts/'"$2"'"'
show "resources/read sns://posts/$1（carol の鍵の投稿）" "$T" resources/read "sns://posts/$1" '"uri":"sns://posts/'"$1"'"'
show "resources/read sns://posts/00000000-0000-7000-8000-000000000000（ない投稿）" "$T" resources/read sns://posts/00000000-0000-7000-8000-000000000000 '"uri":"sns://posts/00000000-0000-7000-8000-000000000000"'
show "resources/read sns://posts/not-a-uuid（形が違う）" "$T" resources/read sns://posts/not-a-uuid '"uri":"sns://posts/not-a-uuid"'
show "resources/read sns://nothing（登録にない）" "$T" resources/read sns://nothing '"uri":"sns://nothing"'
show "resources/read sns://me（トークンなし）" "" resources/read sns://me '"uri":"sns://me"'
echo "== resources/read ui://sns/timeline.html（先頭と _meta）"
rpc "$T" resources/read ui://sns/timeline.html '"uri":"ui://sns/timeline.html"' | sed -E 's/^data: //' | grep '^{' | jq -c '.result.contents[0] | {uri, mimeType, _meta, bytes: (.text|length)}'
echo "== tools/list の get_timeline（_meta）"
rpc "$T" tools/list "" "" | sed -E 's/^data: //' | grep '^{' | jq -c '.result.tools[] | select(.name=="get_timeline") | {name, _meta}'

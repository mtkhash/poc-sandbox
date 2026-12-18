#!/bin/bash
# day37 ステップ5: HTTP（Streamable HTTP）の MCP サーバーを curl で叩く。
# 先に: SNS_API_KEY=… を alice のキーにして seed.sh を流し、sns-mcp -http 127.0.0.1:8104 を起動しておく。API_JWT は alice の JWT
set -u
MCP=${MCP:-http://127.0.0.1:8104/}
API=${API:-http://127.0.0.1:8101}
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"curl","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
j() { curl -s -H 'content-type: application/json' "$@"; }
# 2026-07-28 の呼び出し（セッションなし）。$1=キー $2=道具 $3=引数 $4,$5=ヘッダーの上書き（Mcp-Method・Mcp-Name）
call() {
  curl -si -XPOST "$MCP" -H "Authorization: Bearer $1" -H 'content-type: application/json' -H 'accept: application/json, text/event-stream' \
    -H 'MCP-Protocol-Version: 2026-07-28' -H "Mcp-Method: ${4:-tools/call}" -H "Mcp-Name: ${5:-$2}" \
    -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"'"$2"'","arguments":'"$3"','"$M"'}}'
}
body() { # 状態コードと、結果（SSE の data: か、素の本文）を1行に
  tr -d '\r' | awk 'NR==1{c=$2} /^data: /{d=substr($0,7)} /^[^HEDCWTXc]/ && !/^data:/ && /^[{a-z]/{b=$0} END{print c "\t" (d!=""?d:b)}' \
    | jq -R -r 'split("\t") as [$c,$b] | (try ($b|fromjson|.result // .error|"isError=\(.isError // false) \((.content[0].text|rtrimstr("\n")) // .message)") catch $b) | "\($c) \(.)"' | cut -c1-150
}

PW=correct-horse-battery-91
tok() { j -XPOST $API/tokens -d "{\"name\":\"$1\",\"password\":\"$PW\"}" | jq -r .accessToken; }
mk() { j -XPOST $API/me/api-keys -H "authorization: Bearer $1" -d '{"name":"'"$2"'","scopes":["read"]}'; }
A=$(tok alice); C=$(tok carol)
AK=$(mk $A http-alice | jq -r .key); CK=$(mk $C http-carol | jq -r .key)

echo "== 同じサーバーに、別々のキー（サーバーはキーを持たない）"
printf '%-30s ' "alice のキーで get_me";   call $AK get_me '{}' | body
printf '%-30s ' "carol のキーで get_me";   call $CK get_me '{}' | body
printf '%-30s ' "carol のキーで bob の投稿"; call $CK list_user_posts '{"name":"bob"}' | body
echo "== 認証"
printf '%-30s ' "キーなし";                curl -s -o /dev/null -w '%{http_code} ' -XPOST "$MCP" -d '{}'; curl -si -XPOST "$MCP" -d '{}' | grep -i '^www-authenticate' | cut -c1-90
printf '%-30s ' "でたらめな sns_xxx";      call sns_xxx get_me '{}' | body
echo "== 取り消し"
R=$(mk $A 取り消す用); RK=$(jq -r .key <<<"$R"); RID=$(jq -r .id <<<"$R")
printf '%-30s ' "取り消す前";              call $RK get_me '{}' | body | cut -c1-60
curl -s -o /dev/null -XDELETE $API/me/api-keys/$RID -H "authorization: Bearer $A"
printf '%-30s ' "取り消した後";            call $RK get_me '{}' | body
echo "== 回数の制限（キーごと。25回続けて）"
for i in $(seq 1 25); do call $AK get_me '{}' | body; done | cut -c1-40 | sort | uniq -c
echo "== ヘッダーと本文の食い違い（Mcp-Method・Mcp-Name）"
printf '%-30s ' "Mcp-Name が本文と違う";    call $CK get_me '{}' tools/call get_post | body
printf '%-30s ' "Mcp-Method が違う";       call $CK get_me '{}' tools/list | body

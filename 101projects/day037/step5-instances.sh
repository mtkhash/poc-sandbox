#!/bin/bash
# day37 ステップ5: サーバーを2台にして、1台目で作ったセッションを2台目に持っていく（lb でバラバラに振られる状況）。
# 8105・8106 = -stateful の2台、8104・8107 = セッションなしの2台。KEY は alice の read のキー
set -u
KEY=${KEY:?}
H=(-H "Authorization: Bearer $KEY" -H 'content-type: application/json' -H 'accept: application/json, text/event-stream')
echo "== セッションあり（従来の握手）: 8105 で initialize → そのセッションを 8106 に持っていく"
SID=$(curl -si -XPOST 127.0.0.1:8105/ "${H[@]}" -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"c","version":"0"}}}' | tr -d '\r' | awk -F': ' 'tolower($1)=="mcp-session-id"{print $2}')
echo "Mcp-Session-Id: $SID"
for port in 8105 8106; do
  printf ':%s で tools/list → ' $port
  curl -s -o /dev/null -w '%{http_code}\n' -XPOST 127.0.0.1:$port/ "${H[@]}" -H "Mcp-Session-Id: $SID" -H 'MCP-Protocol-Version: 2025-11-25' -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
done
echo "== セッションなし（2026-07-28）: 同じ呼び出しを、どちらの台にも"
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"c","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
for port in 8104 8107; do
  printf ':%s で tools/call get_me → ' $port
  curl -s -o /dev/null -w '%{http_code}\n' -XPOST 127.0.0.1:$port/ "${H[@]}" -H 'MCP-Protocol-Version: 2026-07-28' -H 'Mcp-Method: tools/call' -H 'Mcp-Name: get_me' -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_me","arguments":{},'"$M"'}}'
done

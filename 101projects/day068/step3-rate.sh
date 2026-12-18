#!/bin/bash
# day68 ステップ3: 回数の制限（day27 のバケツ）が OAuth の道でも効くか。get_me を 25 回続けて、結果の頭を数える。$1=MCP 宛てのトークン
set -u
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"curl","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
for i in $(seq 1 25); do
  curl -s -XPOST http://127.0.0.1:8104/ -H "Authorization: Bearer $1" -H 'content-type: application/json' -H 'accept: application/json, text/event-stream' \
    -H 'MCP-Protocol-Version: 2026-07-28' -H 'Mcp-Method: tools/call' -H 'Mcp-Name: get_me' \
    -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_me","arguments":{},'"$M"'}}' \
    | sed -n 's/^data: //p' | jq -r '.result | "isError=\(.isError // false) \(.content[0].text[0:60])"'
done | sort | uniq -c

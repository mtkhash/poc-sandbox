#!/bin/bash
# day37 ステップ2: MCP サーバー（stdio）に、JSON-RPC を直接流す。SNS_API_KEY と BIN（ビルドしたサーバー）は環境変数で渡す
set -u
# 標準入力を閉じるとサーバーが応答を返す前に終わるので、1秒開けておく
BIN=${BIN:-./sns-mcp}
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"raw","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
echo "== 握手なし（2026-07-28）: server/discover と tools/call"
(printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{'"$M"'}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_me","arguments":{},'"$M"'}}' ; sleep 1) | "$BIN" 2>&1 | cut -c1-700
echo "== 従来の握手（2025-11-25）: initialize → tools/list"
(printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"raw","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' ; sleep 1) | "$BIN" 2>&1 | cut -c1-1200

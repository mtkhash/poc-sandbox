#!/bin/bash
# day68 ステップ3: get_me を 20 回呼んで、1 回あたりの時間（curl の time_total）を出す。$1=Bearer（MCP 宛てのトークンか API キー）
# 1 回目（交換を覚える時は、ここで交換が起きる）と、2〜20 回目の中央値を分けて出す
set -u
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"curl","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
for i in $(seq 1 20); do
  curl -s -o /dev/null -w '%{http_code} %{time_total}\n' -XPOST http://127.0.0.1:8104/ -H "Authorization: Bearer $1" -H 'content-type: application/json' \
    -H 'accept: application/json, text/event-stream' -H 'MCP-Protocol-Version: 2026-07-28' -H 'Mcp-Method: tools/call' -H 'Mcp-Name: get_me' \
    -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_me","arguments":{},'"$M"'}}'
done | python3 -c '
import sys, statistics as st
rows=[l.split() for l in sys.stdin]
codes={}
for c,_ in rows: codes[c]=codes.get(c,0)+1
t=[float(x)*1000 for _,x in rows]
rest=t[1:]
print("codes:", " ".join(f"{k}×{v}" for k,v in codes.items()), f" 1回目 {t[0]:.1f} ms  2〜20回目の中央値 {st.median(rest):.1f} ms (最小 {min(rest):.1f}・最大 {max(rest):.1f})")'

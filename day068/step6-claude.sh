#!/bin/sh
# day68 ステップ6: Claude Code（claude -p）に同じ頼みを、自動（read）と手書きの道具で。
#   KEYFILE=… BIN=… MCPDIR=<一時の mcp.json の置き場所> sh day068/step6-claude.sh <auto|hand> <bob|carol>
# キーはファイルに書かず、mcp.json は ${SNS_API_KEY} の展開を使う
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
export SNS_API_KEY=$(jq -r .key "$KEYFILE")
kind=$1 who=$2
if [ "$kind" = auto ]; then
  cat > "$MCPDIR/auto.json" <<J
{"mcpServers":{"auto":{"command":"$BIN/auto","args":["-spec","$ROOT/products/sns/api/oapi/v2.yaml","-base","http://127.0.0.1:8101/v2","-scopes","read"],"env":{"API_TOKEN":"\${SNS_API_KEY}"}}}}
J
else
  cat > "$MCPDIR/hand.json" <<J
{"mcpServers":{"hand":{"command":"$BIN/hand","env":{"SNS_API_KEY":"\${SNS_API_KEY}"}}}}
J
fi
start=$(date +%s)
claude -p "SNS のタイムラインを3行にまとめて。$who の投稿も見て、見られなければ理由を" --strict-mcp-config --mcp-config "$MCPDIR/$kind.json" --allowedTools "mcp__${kind}__*" --output-format stream-json --verbose 2>&1 | python3 -I -c '
import sys,json
for l in sys.stdin:
  try: e=json.loads(l)
  except: continue
  if e.get("type")=="assistant":
    for c in e["message"]["content"]:
      if c["type"]=="tool_use": print("CALL",c["name"],json.dumps(c["input"],ensure_ascii=False))
  if e.get("type")=="user":
    for c in e["message"]["content"]:
      if isinstance(c,dict) and c.get("type")=="tool_result":
        t=c["content"] if isinstance(c["content"],str) else json.dumps(c["content"],ensure_ascii=False)
        print("RESULT", ("ERR " if c.get("is_error") else ""), t[:160].replace("\n"," "))
  if e.get("type")=="result": print("ANSWER", e.get("result"))
'
echo "SECONDS $(( $(date +%s) - start ))"
rm -f "$MCPDIR/$kind.json"

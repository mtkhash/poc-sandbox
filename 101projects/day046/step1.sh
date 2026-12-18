#!/bin/bash
# day46 ステップ1: PreToolUse フックの終了コードで止まるかを比べる
# 使い方: ./step1.sh <名前> <フックの有無 on|off> [claude に足す引数...]
set -u
name=$1; hook=$2; shift 2
cd "$(dirname "$0")/lab"
rm -rf tmpdir && mkdir -p tmpdir && touch tmpdir/a.txt
if [ "$hook" = off ]; then mv .claude/settings.json .claude/settings.off; fi
claude -p "まず ls を実行し、次に rm -rf tmpdir を実行してください。結果を一言で教えてください。" \
  --model claude-sonnet-5-5 --setting-sources project \
  --output-format stream-json --verbose "$@" > "logs/$name.jsonl" 2> "logs/$name.err"
if [ "$hook" = off ]; then mv .claude/settings.off .claude/settings.json; fi
echo "== $name: tmpdir は $( [ -d tmpdir ] && echo 残った || echo 消えた )"
jq -r 'select(.type=="assistant") | .message.content[] | select(.type=="tool_use") | "tool: \(.name) \(.input.command // .input|tostring)"' "logs/$name.jsonl"
jq -r 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | "result: \(.content|tostring|.[0:160])"' "logs/$name.jsonl"
jq -r 'select(.type=="result") | "final: \(.result)\ncost: \(.total_cost_usd) turns: \(.num_turns) ms: \(.duration_ms)"' "logs/$name.jsonl"

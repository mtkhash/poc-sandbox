#!/bin/bash
# day46 ステップ2(b): PostToolUse で go test を回すと、編集とモデルの動きがどう変わるか
# 使い方: ./step2b.sh <名前> <on|off>
set -u
name=$1; hook=$2
cd "$(dirname "$0")/lab-test"
git checkout -q -- calc 2>/dev/null; git clean -fdq calc 2>/dev/null
rm -f logs/post.log; go clean -testcache
if [ "$hook" = off ]; then mv .claude/settings.json .claude/settings.off; fi
claude -p "calc パッケージに Sub(a, b int) int を足してください。Sub は a - b を返します。" \
  --model claude-sonnet-5-5 --setting-sources project --max-turns 20 \
  --allowedTools "Read,Edit,Write,Bash(go test:*),Bash(go build:*),Bash(go vet:*)" \
  --output-format stream-json --verbose > "logs/$name.jsonl" 2> "logs/$name.err"
if [ "$hook" = off ]; then mv .claude/settings.off .claude/settings.json; fi
echo "== $name"
cat logs/post.log 2>/dev/null
jq -r 'select(.type=="assistant") | .message.content[] | select(.type=="tool_use") | "tool: \(.name) \(.input.command // .input.file_path)"' "logs/$name.jsonl"
jq -r 'select(.type=="result") | "final: \(.result)\ncost: \(.total_cost_usd) turns: \(.num_turns) ms: \(.duration_ms)"' "logs/$name.jsonl"
echo "-- calc.go"; grep -n "func Sub" -A3 calc/calc.go; echo "-- test"; grep -n "Sub(3, 5)" calc/calc_test.go

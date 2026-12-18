#!/bin/bash
# day46 ステップ4: 調べ物を本体でやるか、サブエージェントに任せるか
# 使い方: LAB_DIR=<リポジトリの外> ./step4.sh <名前> <none|same|haiku> <プロンプト>
set -u
name=$1; agent=$2; prompt=$3
day="$(cd "$(dirname "$0")" && pwd)"; repo="$day/.."
lab="${LAB_DIR:?LAB_DIR にリポジトリの外のフォルダーを指定してください}"
rm -rf "$lab" && mkdir -p "$lab/.claude/agents" && cd "$lab" && git init -q
for d in "$repo"/day0[0-4][0-9]; do b=$(basename "$d"); [ "$b" = day046 ] && continue; mkdir -p "$b"; cp "$d/README.md" "$b/"; done
case $agent in
  same) cp "$day/lab-agent/.claude/agents/researcher.md" .claude/agents/ ;;
  haiku) cp "$day/lab-agent/researcher-haiku.md" .claude/agents/researcher.md ;;
esac
tools="Read,Grep,Glob"; [ "$agent" != none ] && tools="$tools,Agent"
t0=$(date +%s)
claude -p "$prompt" --model claude-sonnet-5-5 --setting-sources project --max-turns 40 \
  --allowedTools "$tools" --disallowedTools "Bash,Write,Edit" \
  --output-format stream-json --verbose > "$day/logs-step3/$name.jsonl" 2> /dev/null
t1=$(date +%s)
f="$day/logs-step3/$name.jsonl"
main=$(jq -r 'select(.type=="assistant" and .parent_tool_use_id==null) | .message | select(.usage) | "\(.id) \(.usage.input_tokens + .usage.cache_creation_input_tokens + .usage.cache_read_input_tokens)"' "$f" | uniq | tail -1 | cut -d' ' -f2)
nmain=$(jq -r 'select(.type=="assistant" and .parent_tool_use_id==null) | .message.content[] | select(.type=="tool_use") | .name' "$f" | sort | uniq -c | tr '\n' ' ')
nsub=$(jq -r 'select(.type=="assistant" and .parent_tool_use_id!=null) | .message.content[] | select(.type=="tool_use") | .name' "$f" | sort | uniq -c | tr '\n' ' ')
echo "== $name ($agent) 全体 $((t1-t0))秒 本体の最後の入力=$main"
echo "  本体のツール: $nmain"
echo "  子のツール: $nsub"
jq -s -r 'map(select(.type=="result")) | last | "  cost: \(.total_cost_usd) ms: \(.duration_ms) turns: \(.num_turns)\n  models: \(.modelUsage|to_entries|map("\(.key)=$\(.value.costUSD|tostring|.[0:6])")|join(" "))"' "$f"
jq -s -r 'map(select(.type=="result")) | last | .result' "$f" > "$day/logs-step3/$name.txt"

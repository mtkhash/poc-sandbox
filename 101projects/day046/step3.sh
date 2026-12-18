#!/bin/bash
# day46 ステップ3: スキルの description と、読み込まれるトークン・呼ばれる回数
# 使い方: ./step3.sh <名前> <none|specific|vague|manual> <プロンプト>
set -u
name=$1; variant=$2; prompt=$3
# リポジトリの中で動かすと、モデルが git のルートに出て本物の day を作った（day46 ステップ3）。外に複製して動かす
src="$(cd "$(dirname "$0")/lab-skill" && pwd)"
lab="${LAB_DIR:?LAB_DIR にリポジトリの外のフォルダーを指定してください}"
rm -rf "$lab" && mkdir -p "$lab/.claude/skills" "$lab/logs" && cd "$lab"
git init -q && cp -R "$src/.claude/commands" .claude/ && cp -R "$src/day045" .
[ "$variant" != none ] && cp -R "$src/variants/$variant/"* .claude/skills/
claude -p "$prompt" --model claude-sonnet-5-5 --setting-sources project --max-turns 10 \
  --allowedTools "Read,Edit(./**),Bash(ls:*),Bash(mkdir:*),Skill" \
  --output-format stream-json --verbose > "logs/$name.jsonl" 2> "logs/$name.err"
echo "== $name ($variant): $prompt"
jq -r 'select(.type=="system" and .subtype=="init") | "skills: \(.skills//[]|join(",")) slash: \(.slash_commands|map(select(test("new-day|tips|hello")))|join(","))"' "logs/$name.jsonl"
jq -r 'select(.type=="assistant") | .message | select(.usage) | "\(.id) in=\(.usage.input_tokens + .usage.cache_creation_input_tokens + .usage.cache_read_input_tokens)"' "logs/$name.jsonl" | uniq | awk '{print "  call"NR": "$2}'
jq -r 'select(.type=="assistant") | .message.content[] | select(.type=="tool_use") | "tool: \(.name) \(.input|tostring|.[0:80])"' "logs/$name.jsonl"
jq -r 'select(.type=="result") | "final: \(.result|.[0:120])\ncost: \(.total_cost_usd) turns: \(.num_turns)"' "logs/$name.jsonl"
cp "logs/$name.jsonl" "$src/../logs-step3/" 2>/dev/null; ls -d day04* 2>/dev/null | tr '\n' ' '; echo

#!/bin/bash
# day46 ステップ2(a): Stop フックが毎回 exit 2 を返すと終われるか
# 使い方: [CHECK_ACTIVE=1] ./step2a.sh <名前> [claude に足す引数...]
set -u
name=$1; shift
cd "$(dirname "$0")/lab-stop"
rm -f logs/stop.jsonl logs/stop.log
claude -p "17 × 23 はいくつですか。数字だけ答えてください。" \
  --model claude-sonnet-5-5 --setting-sources project \
  --output-format stream-json --verbose "$@" > "logs/$name.jsonl" 2> "logs/$name.err"
echo "== $name: Stop フック $(wc -l < logs/stop.jsonl | tr -d ' ')回"
cat logs/stop.log
jq -r 'select(.type=="assistant") | .message.content[] | select(.type=="text") | "text: \(.text|.[0:80])"' "logs/$name.jsonl"
jq -r 'select(.type=="result") | "subtype: \(.subtype) cost: \(.total_cost_usd) turns: \(.num_turns) ms: \(.duration_ms)"' "logs/$name.jsonl"

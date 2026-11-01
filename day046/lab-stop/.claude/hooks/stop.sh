#!/bin/bash
# Stop: いつも「まだ終わらないで」と返す（day46 ステップ2）
# CHECK_ACTIVE=1 なら stop_hook_active が true の時は通す。安全のため 15回目で必ず通す
input=$(cat)
dir="$(dirname "$0")/../../logs"
echo "$input" >> "$dir/stop.jsonl"
n=$(wc -l < "$dir/stop.jsonl" | tr -d ' ')
active=$(echo "$input" | jq -r '.stop_hook_active')
echo "$(date +%T) n=$n active=$active" >> "$dir/stop.log"
if [ "${CHECK_ACTIVE:-0}" = 1 ] && [ "$active" = true ]; then exit 0; fi
if [ "$n" -ge 15 ]; then exit 0; fi
echo "まだ終わらないでください。答えをもう一度確かめてください。" >&2
exit 2

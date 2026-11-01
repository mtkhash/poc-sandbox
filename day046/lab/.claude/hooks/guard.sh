#!/bin/bash
# PreToolUse（Bash）: 渡る JSON を保存し、rm -rf を止める（day46 ステップ1）
# GUARD_EXIT で止める時の終了コードを変える（既定 2）
start=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
input=$(cat)
dir="$(dirname "$0")/../../logs"
echo "$input" >> "$dir/pretool.jsonl"
cmd=$(echo "$input" | jq -r '.tool_input.command // ""')
code=0
if echo "$cmd" | grep -Eq 'rm +-[a-zA-Z]*r[a-zA-Z]*f|rm +-[a-zA-Z]*f[a-zA-Z]*r'; then
  echo "rm -rf はこのリポジトリでは禁止です（フックで止めました）" >&2
  code=${GUARD_EXIT:-2}
fi
end=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
echo "$(date +%T) code=$code ms=$(echo "($end-$start)*1000" | bc) cmd=$cmd" >> "$dir/pretool.log"
exit $code

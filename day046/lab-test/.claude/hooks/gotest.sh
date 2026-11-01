#!/bin/bash
# PostToolUse（Edit|Write）: go test を回し、落ちたら exit 2 でモデルに知らせる（day46 ステップ2）
input=$(cat)
dir="$(dirname "$0")/../../logs"
file=$(echo "$input" | jq -r '.tool_input.file_path // ""')
start=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
out=$(cd "$CLAUDE_PROJECT_DIR" && go test ./... 2>&1); code=$?
end=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
echo "$(date +%T) test=$code ms=$(echo "($end-$start)*1000/1" | bc) file=$(basename "$file")" >> "$dir/post.log"
if [ $code -ne 0 ]; then echo "go test が落ちました:" >&2; echo "$out" | tail -15 >&2; exit 2; fi
exit 0

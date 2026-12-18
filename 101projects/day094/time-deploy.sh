#!/usr/bin/env bash
# day94 ステップ2: push してから Pages の URL が新しい中身を返すまでの秒数を測る
# 使い方: time-deploy.sh <リポジトリのディレクトリ> <URL> <新しい中身に含まれる文字列>
set -euo pipefail
dir=$1 url=$2 marker=$3
start=$(date +%s)
git -C "$dir" push -q origin main
echo "push 完了: $(( $(date +%s) - start ))s"
while :; do
  body=$(curl -s -H 'Cache-Control: no-cache' "$url?t=$(date +%s%N)" || true)
  if grep -q "$marker" <<<"$body"; then break; fi
  sleep 2
done
echo "公開まで: $(( $(date +%s) - start ))s"

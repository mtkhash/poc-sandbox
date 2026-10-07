#!/bin/bash
# 標準出力・標準エラーに書くだけのアプリ。ファイルには一切書かない
# 行頭の <N> は systemd に優先度（syslogのレベル）を伝える書き方（3=err, 4=warning, 6=info）
i=0
while true; do
  i=$((i+1))
  echo "tick $i"                                   # stdout → 既定で info
  if (( i % 3 == 0 )); then echo "<4>slow response: ${i}00ms"; fi
  if (( i % 5 == 0 )); then echo "db connection failed (attempt $i)" >&2; fi   # stderr → これも既定では info
  if (( i % 5 == 0 )); then echo "<3>giving up on request $i" >&2; fi
  sleep 1
done

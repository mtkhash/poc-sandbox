#!/bin/sh
# コンテナの中で動かす。strace なし・ありで 1000 回ずつ流し、ありの時は -c で集計する（day45 ステップ1）
pkill server; pkill strace; sleep 0.3
./bin/server & sleep 0.5
for m in -new ""; do echo "== strace なし $m"; ./bin/client $m; ./bin/client $m; done
P=$(pgrep -x server)
for m in -new ""; do
  echo "== strace あり $m"
  strace -f -c -p $P -o /tmp/c$m.txt & S=$!; sleep 0.5
  ./bin/client $m; kill -INT $S; wait $S 2>/dev/null; head -25 /tmp/c$m.txt
done

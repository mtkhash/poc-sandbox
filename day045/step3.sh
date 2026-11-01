#!/bin/bash
# コンテナの中で動かす。何もしない接続・一斉のリクエスト・/sleep と /block の同時でスレッドとメモリを見る（day45 ステップ3）
pkill -x strace; pkill -x server; pkill -x conns; sleep 0.5
./bin/server & P=$!; sleep 0.5
st() { echo "$1: スレッド $(awk '/^Threads/{print $2}' /proc/$P/status)  RSS $(awk '/^VmRSS/{print $2/1024}' /proc/$P/status) MB  fd $(ls /proc/$P/fd | wc -l)"; }
st "起動直後"
echo "== (a) 何もしない接続"
for n in 1000 10000; do
  ./bin/conns -mode idle -n $n -d 4s & C=$!; sleep 3; st "$n 本"; wait $C; sleep 1
done
st "切った後"
echo "== (b) 1000 本から一斉に"
./bin/conns -mode burst -n 1000 -wait 2s & C=$!; sleep 1
strace -f -e trace=epoll_pwait,read,write -p $P -o /tmp/b.txt & S=$!; wait $C; sleep 0.3; kill -INT $S; wait $S 2>/dev/null
awk '/epoll_pwait/ && /= [0-9]+$/ {n=$NF+0; if (n>0) {w++; ev+=n; if (n>mx) mx=n}} /read resumed>"GET/ {r++} / write\(/ && /HTTP/ {wr++}
  END {printf "知らせのあった epoll_pwait %d 回・知らせ %d 件（1回平均 %.1f・最大 %d）・read %d・write %d\n", w, ev, ev/w, mx, r, wr}' /tmp/b.txt
st "一斉の後"
echo "== (c) 100 本同時"
for p in /sleep /block; do
  ./bin/conns -mode par -n 100 -path $p & C=$!; sleep 0.6; st "$p の最中"; wait $C
done
st "終わった後"

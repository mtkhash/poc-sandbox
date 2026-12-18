#!/bin/bash
# コンテナの中で動かす。上限 1024 で Close を忘れた時の fd の漏れを数える（day45 ステップ4）
start() { pkill -x server; sleep 0.5; (ulimit -n ${LIM:-1024}; exec env $1 ./bin/server) & P=$!; sleep 0.5; grep "open files" /proc/$P/limits; }
if [ "$1" != b ]; then
echo "== (a) サーバーの /leak（GC あり）"; start; ./bin/leak -mode server -path /leak -pid $P
echo "== (a') サーバーの /leak（GOGC=off）"; start GOGC=off; ./bin/leak -mode server -path /leak -pid $P
echo "== (c) サーバーの /file（defer Close）"; start; ./bin/leak -mode server -path /file -pid $P
fi
LIM=1048576 start
echo "== (b) クライアントで Body を読まず閉じない"; (ulimit -n 1024; ./bin/leak -mode client)
echo "  サーバーの fd $(ls /proc/$P/fd | wc -l)"
echo "== (c) クライアントで Body を読んで閉じる"; (ulimit -n 1024; ./bin/leak -mode client -close)

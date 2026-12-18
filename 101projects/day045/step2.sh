#!/bin/bash
# コンテナの中で動かす。接続を3本開いたまま fd の表を見て、1本切った後の番号と /file のシステムコールを見る（day45 ステップ2）
pkill -x strace; pkill -x server; sleep 0.5
./bin/server & P=$!; sleep 0.5
fds() { ls -l /proc/$P/fd | awk 'NR>1{print $9, $11}' | tr '\n' ' '; echo; }
echo "== 上限"; ulimit -Sn; ulimit -Hn; grep "open files" /proc/$P/limits
echo "== 最初"; fds
exec 10<>/dev/tcp/127.0.0.1/8080; exec 11<>/dev/tcp/127.0.0.1/8080; exec 12<>/dev/tcp/127.0.0.1/8080; sleep 0.3
echo "== 3本"; fds
exec 11>&-; sleep 0.3
echo "== 2本目を切った"; fds
exec 13<>/dev/tcp/127.0.0.1/8080; sleep 0.3
echo "== 1本足した"; fds
echo "== /file を strace（全部）"
strace -f -p $P -o /tmp/f.txt & S=$!; sleep 0.5
curl -s -o /dev/null localhost:8080/file; sleep 0.3; kill -INT $S; wait $S 2>/dev/null
grep -vE "futex|nanosleep|epoll_pwait|resumed>|<unfinished|attached|detached" /tmp/f.txt | sed -E 's/^[0-9]+ +//' | cut -c1-110

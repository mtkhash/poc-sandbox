#!/bin/sh
# day73 ステップ5: CPU 5ms〜1秒ぶん（手元の Node で見積もった n）を、Workers と Cloud Run に5回ずつ送る
set -eu
cd "$(dirname "$0")"
W=$(cat logs/workers-url); C=$(cat logs/cloudrun-url)
for t in 5 10 20 50 100 300 1000; do
  n=$(python3 -c "import json;print(json.loads(open('logs/step5-n.txt').read().splitlines()[1])['$t'])")
  w=""; c=""
  for i in 1 2 3 4 5; do
    w="$w $(curl -s -o /tmp/day73-b -w '%{http_code}/%{time_total}' "$W/cpu?n=$n")$(grep -o 'error code: [0-9]*' /tmp/day73-b | sed 's/error code: /:/' || true)"
    c="$c $(curl -s -w '%{http_code}' "$C/cpu?n=$n" | python3 -c 'import sys,json;s=sys.stdin.read();print(json.loads(s[:-3])["ms"],"ms/",s[-3:],sep="")')"
  done
  echo "CPU ${t}ms（n=${n}）| Workers:$w | Cloud Run:$c"
done
rm -f /tmp/day73-b

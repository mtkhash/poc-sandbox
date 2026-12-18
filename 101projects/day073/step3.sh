#!/bin/sh
# day73 ステップ3: 米国東部（us-east4）の測る係から、毎回新しい接続で10回ずつ叩く。
set -eu
cd "$(dirname "$0")"
T=$(gcloud auth print-identity-token)
P=$(cat logs/prober-url)
run() { # $1=名前 $2=URL
  curl -s -G -H "Authorization: Bearer $T" "$P/probe" --data-urlencode "url=$2" -d n=1 >/dev/null   # 温める
  curl -s -G -H "Authorization: Bearer $T" "$P/probe" --data-urlencode "url=$2" -d n=10 |
    python3 -c "
import json,sys,statistics as st
d=json.load(sys.stdin)['results']
t=[r['ttfb'] for r in d]
extra=''
if 'ran' in d[0]['body']:
    b=[json.loads(r['body']) for r in d]
    extra=f\" 入口={b[0]['entry']} 動いた所={sorted(set(x['ran'] for x in b))} 東京の3回={[x['each'] for x in b][:3]} placement={d[0].get('placement','なし')}\"
print(f'$1: TTFB 中央値 {st.median(t):.0f}ms 範囲 {min(t)}-{max(t)} TLS {st.median(r[\"tls\"] for r in d):.0f}ms{extra}')"
}
run "a Workers /" "$(cat logs/workers-url)/"
run "a Cloud Run(東京) /" "$(cat logs/cloudrun-url)/"
run "b ①何もしない /origin?n=3" "$(cat logs/workers-url)/origin?n=3"
run "b ②東京に置く /origin?n=3" "$(cat logs/workers-tokyo-url)/origin?n=3"

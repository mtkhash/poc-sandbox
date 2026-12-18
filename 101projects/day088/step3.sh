#!/bin/sh
# day88 ステップ3: 起動（10 回）・メモリ（一覧の直後と最後までスクロールした後）・投稿（3 回）を、SwiftUI と RN で測る
# 前提: SNS を動かし、step3-seed.mjs で mobilesim のタイムラインに 500 件。アプリはステップ2でログイン済み（refresh を Keychain に持つ）。
#       build/swift2・build/rn2 に Release・ad-hoc 署名の .app。step3-collect.py を localhost:9988 で動かしておく
# 使い方: cd day088 && sh step3.sh > step3.txt 2>&1
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
EV="$D/build/step3-events.jsonl"
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
fp() { /usr/bin/footprint -p "$1" -f bytes 2>/dev/null | sed -n 's/.*Footprint: \([0-9]*\) B.*/\1/p' | head -1; }
# 時刻 $2 より後に、アプリ $1 の出来事 $3 が届くまで待つ（30 秒まで）
waitev() {
  n=0   # i は呼ぶ側の回の番号なので使わない（最初の計測では、ここで i を上書きし、表の「回」が待った回数になった）
  while [ $n -lt 300 ]; do
    python3 -I - "$EV" "$1" "$2" "$3" <<'PY' && return 0
import json,sys
ev,app,t0,name=sys.argv[1],sys.argv[2],float(sys.argv[3]),sys.argv[4]
for l in open(ev):
    e=json.loads(l)
    if e['app']==app and e['ev']==name and e['t']>t0: sys.exit(0)
sys.exit(1)
PY
    perl -e 'select(undef,undef,undef,0.1)'; n=$((n+1))
  done
  return 1
}
# 時刻 $2 より後のアプリ $1 の出来事を、t0 からの ms で 1 行に
row() {
  python3 -I - "$EV" "$1" "$2" "$3" <<'PY'
import json,sys
ev,app,t0,label=sys.argv[1],sys.argv[2],float(sys.argv[3]),sys.argv[4]
es={}
for l in open(ev):
    e=json.loads(l)
    if e['app']==app and e['t']>t0: es.setdefault(e['ev'],e)
fs,fr=es.get('first_screen'),es.get('first_row')
cell=lambda e:f"{e['t']-t0:.0f}" if e else '-'
since=lambda e:f"{e['sinceStart']:.0f}" if e and 'sinceStart' in e else '-'
print(f"| {label} | {cell(fs)} | {cell(fr)} | {since(fs)} | {since(fr)} |")
PY
}

launch() { # bundle → pid
  X launch "$SIM" "$1" | awk '{print $2}'
}

for APP in swift rn; do
  [ $APP = swift ] && B=dev.example.snsswift || B=dev.example.snsrn
  echo "== $APP 起動（simctl launch の直前からの ms。Swift は p_starttime からの ms も）"
  echo "| 回 | 最初の画面 | 1 件目の行 | 最初の画面（プロセスの開始から） | 1 件目（同） |"
  echo "|---|---|---|---|---|"
  for i in 0 1 2 3 4 5 6 7 8 9 10; do
    X terminate "$SIM" "$B" >/dev/null 2>&1
    perl -e 'select(undef,undef,undef,1.5)'
    t0=$(now)
    pid=$(launch $B)
    waitev $APP "$t0" first_row || echo "| $i | 1 件目が 30 秒で届かない | | | |"
    [ $i = 0 ] && row $APP "$t0" "0（慣らし）" || row $APP "$t0" "$i"
  done
  # 最後の回のプロセスで、メモリ
  perl -e 'select(undef,undef,undef,3)'
  echo "== $APP メモリ（footprint、バイト）"
  echo "一覧の直後 pid=$pid footprint=$(fp $pid)"
  echo "スクロール中の CPU（ps の %cpu、1 秒ごと）:"
  (for s in $(seq 1 400); do ps -o %cpu= -p $pid 2>/dev/null | tr -d ' ' ; sleep 1; done) > "$D/build/step3-cpu-$APP.txt" &
  CPUJOB=$!
  ts=$(now)
  (cd "$D/maestro" && sh ../maestro.sh test -e APP=$B scroll.yaml > "$D/build/step3-scroll-$APP.log" 2>&1)
  te=$(now)
  kill $CPUJOB 2>/dev/null
  echo "  $(tr '\n' ' ' < "$D/build/step3-cpu-$APP.txt")"
  echo "スクロール（120 回はじく）: $(( (te-ts)/1000 )) 秒（Maestro の起動を含む）、いちばん古い投稿が見えたか: $(grep -q 'is visible... COMPLETED' "$D/build/step3-scroll-$APP.log" && echo 見えた || echo 見えない)"
  echo "最後までスクロールした後 pid=$pid footprint=$(fp $pid)"
  python3 -I - "$EV" $APP "$ts" <<'PY'
import json,sys
ev,app,t0=sys.argv[1],sys.argv[2],float(sys.argv[3])
for l in open(ev):
    e=json.loads(l)
    if e['app']==app and e['t']>t0 and e['ev']=='end': print('end の出来事:', {k:v for k,v in e.items() if k not in('app','t','recv','sinceStart')})
PY

  echo "== $APP 投稿（ボタンから、先頭の行が描かれるまでの ms。アプリの中で測る）"
  ts=$(now)
  (cd "$D/maestro" && sh ../maestro.sh test -e APP=$B post.yaml > "$D/build/step3-post-$APP.log" 2>&1)
  grep -q COMPLETED "$D/build/step3-post-$APP.log" || tail -5 "$D/build/step3-post-$APP.log"
  python3 -I - "$EV" $APP "$ts" <<'PY'
import json,sys
ev,app,t0=sys.argv[1],sys.argv[2],float(sys.argv[3])
print(' '.join(f"{json.loads(l)['ms']:.0f}" for l in open(ev) if json.loads(l)['app']==app and json.loads(l)['ev']=='post_shown' and json.loads(l)['t']>t0))
PY
done

echo "== Cache.db に /v2 の行が増えたか（no-store の後）"
sh "$D/step3-cache.sh"

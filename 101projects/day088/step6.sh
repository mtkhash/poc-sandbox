#!/bin/sh
# day88 ステップ6: simctl push（APNs を通らない）で、アプリが 裏・前（出す／出さない）・止まっている 時に通知が出るか、押して投稿が開くか
# 前提: 両方のアプリが入っていてログイン済み、通知を許可済み（maestro/allow.yaml）。受け口 step3-collect.py が build/step6-events.jsonl に書いている
# 使い方: cd day088 && sh step6.sh swift|rn > build/step6-<app>.txt 2>&1
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
APP=$1
case $APP in
  swift) B=dev.example.snsswift ;;
  rn) B=dev.example.snsrn ;;
esac
POST=${POST:-01a276f9-560b-7ed3-822f-f9decca9a57d} # 一覧の 31 件目（画面の外。開いた時にスクロールして強調するか）
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
EV="$D/build/step6-events.jsonl"

payload() { # $1 = 見出し → push/<app>-<見出し>.apns
  f="$D/push/$APP-$1.apns"
  sed "s/__BUNDLE__/$B/; s/__LABEL__/$1/; s/__POST__/$POST/" "$D/push/like.apns.tmpl" > "$f"
  echo "$f"
}
push() { # $1 = 見出し
  f=$(payload "$1")
  TP=$(now); printf 'simctl push: '; X push "$SIM" "$B" "$f" 2>&1
}
shot() { X io "$SIM" screenshot "$D/step6-$1-$APP.png" >/dev/null 2>&1 && echo "screenshot step6-$1-$APP.png"; }
# Maestro を先に立ち上げ、準備ができた（1 つ目の命令が終わった）のを見てから push し、バナーを押させる
push_and_tap() { # $1 = 見出し
  log="$D/build/step6-maestro-banner-$APP-$1.log"
  sh "$D/maestro.sh" test -e APP="$B" "$D/maestro/banner.yaml" > "$log" 2>&1 &
  mp=$!
  n=0; until grep -q "Wait for animation" "$log" 2>/dev/null || [ $n -ge 240 ]; do sleep 0.5; n=$((n+1)); done
  push "$1"; sleep 1.5; shot "$1"
  wait $mp; echo "maestro banner: exit $? ($(grep -Eo 'Tap on [^.]*\.\.\. (COMPLETED|FAILED)' "$log" | tr '\n' ' '))"
}
events() { # $1 = t0 → この間に来た通知の出来事。ms は push した時刻（TP）から
  python3 -I - "$EV" "$1" "$APP" "$TP" <<'PY'
import json,sys
ev,t0,app,tp=sys.argv[1],float(sys.argv[2]),sys.argv[3],float(sys.argv[4])
for l in open(ev):
    e=json.loads(l)
    if e['app']!=app or e['t']<t0 or not e['ev'].startswith('notif'): continue
    rest={k:v for k,v in e.items() if k not in ('app','ev','t','recv','sinceStart')}
    print(f"  {e['ev']} push から {e['t']-tp:+.0f}ms {rest}")
PY
}
# RN の lab.foreground は AsyncStorage（manifest.json）に、止めた状態で書く
rn_foreground() { # $1 = none | 空（消す）
  d=$(X get_app_container "$SIM" "$B" data)
  m="$d/Library/Application Support/$B/RCTAsyncLocalStorage_V1/manifest.json"
  python3 -I - "$m" "$1" <<'PY'
import json,sys
m,v=sys.argv[1],sys.argv[2]
d=json.load(open(m))
if v: d['lab.foreground']=v
else: d.pop('lab.foreground',None)
json.dump(d,open(m,'w'))
PY
}

TP=0
echo "== $APP ($B)  postId=$POST"

echo "-- (a) 裏にいる時（ホームに戻す。終わらせない）"
# 初めは設定のアプリを前に出したが、3 秒では切り替えの途中で willPresent が呼ばれ、10 秒にすると、設定の上のバナーを Maestro が文字で見つけられなかった
X launch "$SIM" "$B" >/dev/null; sleep 4
sh "$D/maestro.sh" test -e APP="$B" "$D/maestro/home.yaml" > "$D/build/step6-maestro-home-$APP.log" 2>&1; sleep 3
t0=$(now); push_and_tap bg; sleep 10; shot bg-open
events "$t0"

echo "-- (b) 前にいる時・出す設定（willPresent で banner）"
X launch "$SIM" "$B" >/dev/null; sleep 3
t0=$(now); push fg; sleep 2; shot fg; sleep 3
events "$t0"

echo "-- (b') 前にいる時・出さない設定（willPresent で何も返さない）"
X terminate "$SIM" "$B" >/dev/null 2>&1; sleep 1
if [ "$APP" = swift ]; then
  X launch "$SIM" "$B" -lab.foreground none >/dev/null  # 引数は UserDefaults の引数の領域に入る（その起動の間だけ）
else
  rn_foreground none; X launch "$SIM" "$B" >/dev/null
fi
sleep 6
t0=$(now); push fgnone; sleep 2; shot fgnone; sleep 3
events "$t0"
[ "$APP" = rn ] && { X terminate "$SIM" "$B" >/dev/null 2>&1; rn_foreground ""; }

echo "-- (c) 止まっている時（terminate の後）"
X terminate "$SIM" "$B" >/dev/null 2>&1; sleep 2
t0=$(now); push_and_tap term; sleep 25; shot term-open  # 起動して refresh・一覧の読み込みの後に飛ぶ（負荷が高いと 10 秒では一覧の前だった）
events "$t0"
echo "  pid: $(X spawn "$SIM" launchctl list 2>/dev/null | grep "$B" | awk '{print $1}')"

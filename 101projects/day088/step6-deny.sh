#!/bin/sh
# day88 ステップ6: 通知を拒否した時に simctl push すると出るか。
# 許可を切る手段を 2 つ試して諦めた: 設定の画面を Maestro で押す（iOS 27 の一覧で Notifications に届かない・検索の後に別の画面へ進んだ）、
# simctl privacy reset all（notifications は含まれず、許可のままだった）。
# そこで、bundle id を替えた写し（<id>.deny）を ad-hoc で署名し直して新しく入れ、出てきた許可のダイアログで Don't Allow を押す
# 使い方: cd day088 && sh step6-deny.sh swift|rn > build/step6-deny-<app>.txt 2>&1
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
APP=$1
case $APP in
  swift) SRC="$D/build/swift2/Build/Products/Release-iphonesimulator/SnsSwift.app"; B=dev.example.snsswift.deny ;;
  rn) SRC="$D/build/rn5/Build/Products/Release-iphonesimulator/snsrn.app"; B=dev.example.snsrn.deny ;;
esac
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
EV="$D/build/step6-events.jsonl"
W="$D/build/deny-$APP.app"
rm -rf "$W"; cp -R "$SRC" "$W"
plutil -replace CFBundleIdentifier -string "$B" "$W/Info.plist"
codesign --force --deep -s - "$W" >/dev/null 2>&1 && echo "写しを作り署名し直した: $B"
X uninstall "$SIM" "$B" >/dev/null 2>&1
X install "$SIM" "$W" && echo "install ok"
t0=$(now)
X launch "$SIM" "$B" >/dev/null; sleep 8
X io "$SIM" screenshot "$D/step6-deny-prompt-$APP.png" >/dev/null 2>&1 && echo "screenshot step6-deny-prompt-$APP.png"
sh "$D/maestro.sh" test -e APP="$B" "$D/maestro/dontallow.yaml" > "$D/build/step6-maestro-dontallow-$APP.log" 2>&1
echo "maestro Don't Allow: exit $? ($(grep -Eo 'Tap on [^.]*\.\.\. (COMPLETED|FAILED)' "$D/build/step6-maestro-dontallow-$APP.log" | tr '\n' ' '))"
sleep 3
sed "s/__BUNDLE__/$B/; s/__LABEL__/denied/; s/__POST__/x/" "$D/push/like.apns.tmpl" > "$D/push/$APP-denied.apns"
printf 'simctl push（前にいる時）: '; X push "$SIM" "$B" "$D/push/$APP-denied.apns" 2>&1; sleep 2
X io "$SIM" screenshot "$D/step6-denied-fg-$APP.png" >/dev/null 2>&1 && echo "screenshot step6-denied-fg-$APP.png"
sh "$D/maestro.sh" test -e APP="$B" "$D/maestro/home.yaml" > /dev/null 2>&1; sleep 3
printf 'simctl push（裏にいる時）: '; X push "$SIM" "$B" "$D/push/$APP-denied.apns" 2>&1; sleep 2
X io "$SIM" screenshot "$D/step6-denied-bg-$APP.png" >/dev/null 2>&1 && echo "screenshot step6-denied-bg-$APP.png"
python3 -I - "$EV" "$APP" "$t0" <<'PY'
import json,sys
ev,app,t0=sys.argv[1],sys.argv[2],float(sys.argv[3])
for l in open(ev):
    e=json.loads(l)
    if e['app']==app and e['t']>=t0 and (e['ev'].startswith('notif') or e['ev'].startswith('apns')):
        print('  ',e['ev'],{k:v for k,v in e.items() if k in ('shown','postId','granted','status','ios','code','message','length')})
PY
X uninstall "$SIM" "$B" && echo "写しを消した"

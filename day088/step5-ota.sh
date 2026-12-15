#!/bin/sh
# day88 ステップ5 B: RN の OTA（expo-updates と自前の更新サーバー）。何回目の起動で新しい JS が出るか・待つ設定・runtimeVersion の食い違い・壊れた更新
# 前提: rn/ に expo-updates（app.json の updates.url = http://127.0.0.1:8188/api/manifest、runtimeVersion day88-1）。
#       アプリはログイン済み（refresh を Keychain に持つ）。消して入れ直すと client_id が消えるので、上書きで入れる
# 使い方: cd day088 && sh step5-ota.sh > build/step5-ota.txt 2>&1
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
B=dev.example.snsrn
DEV=/Applications/Xcode.app/Contents/Developer
X() { DEVELOPER_DIR=$DEV xcrun simctl "$@"; }
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
EV="$D/build/step5-events.jsonl"
SRVLOG="$D/build/step5-server.jsonl"
APP="$D/build/rn5/Build/Products/Release-iphonesimulator/snsrn.app"
OTA="$D/rn/src/ota.ts"

# ---- 書き出し: ota.ts の印を替えて npx expo export（終わったら v1 に戻す）
export_as() { # $1 = 印, $2 = BROKEN(true/false), $3 = 出力先
  sed -i '' "s/^export const OTA_LABEL = .*/export const OTA_LABEL = '$1';/; s/^const BROKEN = .*/const BROKEN = $2;/" "$OTA"
  (cd "$D/rn" && npx expo export -p ios --output-dir "$3" >/dev/null 2>&1) || echo "export $1 失敗"
  sed -i '' "s/^export const OTA_LABEL = .*/export const OTA_LABEL = 'v1';/; s/^const BROKEN = .*/const BROKEN = false;/" "$OTA"
  echo "書き出し $1: $(ls "$3/_expo/static/js/ios/") $(cat "$3"/_expo/static/js/ios/*.hbc | wc -c | tr -d " ") バイト"
}

SRV=
server() { # $1 = dist|none, $2 = runtimeVersion, $3 = FORCE
  [ -n "$SRV" ] && kill "$SRV" 2>/dev/null; sleep 0.5
  FORCE=${3:-} node "$D/updates-server/server.mjs" "$1" "${2:-day88-1}" >> "$SRVLOG" 2>/dev/null &
  SRV=$!; sleep 1
  echo "-- 更新サーバー: $(basename "$1") rv=${2:-day88-1} ${3:+FORCE}"
}

# ---- 1 回の起動: terminate → launch → ota の出来事を待つ → 12 秒待って（裏の取得を終わらせる）次へ
# 出す列: 回・出た印・updateId の先頭・isEmbeddedLaunch・isEmergencyLaunch・最初の画面までの ms・この起動の間のサーバーへの要求
COL=$(python3 -c 'print()')
launch_once() { # $1 = 見出しの回
  X terminate "$SIM" $B >/dev/null 2>&1; sleep 1.5
  t0=$(now)
  X launch "$SIM" $B >/dev/null 2>&1
  sleep ${WAIT:-12}
  t1=$(now)
  python3 -I - "$EV" "$SRVLOG" "$t0" "$t1" "$1" <<'PY'
import json,sys
ev,srv,t0,t1,label=sys.argv[1],sys.argv[2],float(sys.argv[3]),float(sys.argv[4]),sys.argv[5]
es=[json.loads(l) for l in open(ev)]
es=[e for e in es if e['app']=='rn' and t0<e['t']<=t1]
ota=next((e for e in es if e['ev']=='ota'),None)
fs=next((e for e in es if e['ev']=='first_screen'),None)
fr=next((e for e in es if e['ev']=='first_row'),None)
rs=[json.loads(l) for l in open(srv) if l.startswith('{')]
rs=[r for r in rs if t0<r['t']<=t1]
req=', '.join(f"{r['path']}{'('+r['f'].split('/')[-1]+')' if r.get('f') else ''}={r['status']}@{r['t']-t0:.0f}" for r in rs) or 'なし'
if ota:
    print(f"| {label} | {ota['label']} | {(ota.get('updateId') or '-')[:8]} | {ota.get('isEmbeddedLaunch')} | {ota.get('isEmergencyLaunch')} {ota.get('emergencyLaunchReason') or ''} | {fs['t']-t0:.0f} | {fr['t']-t0 if fr else '-'} | {req} |")
else:
    print(f"| {label} | 出来事なし（JS が動かなかった） | - | - | - | - | - | {req} |")
PY
}
head_row() {
  echo "| 回 | 出た印 | updateId | isEmbeddedLaunch | isEmergencyLaunch | 最初の画面（ms） | 1 件目（ms） | この起動の間のサーバーへの要求（道=status@launch からの ms） |"
  echo "|---|---|---|---|---|---|---|---|"
}

: > "$EV"; : > "$SRVLOG"
python3 -I "$D/step3-collect.py" "$EV" & COLL=$!
trap 'kill $COLL $SRV 2>/dev/null' EXIT

echo "== 書き出し（v2・v3・v4・壊れた更新）"
rm -rf "$D/build/ota"; mkdir -p "$D/build/ota"
export_as v2 false "$D/build/ota/v2"
export_as v3 false "$D/build/ota/v3"
export_as v4 false "$D/build/ota/v4"
export_as broken true "$D/build/ota/broken"

X boot "$SIM" 2>/dev/null; X bootstatus "$SIM" -b >/dev/null 2>&1
echo "== 入れる（埋め込み = v1、上書き）"
X terminate "$SIM" $B >/dev/null 2>&1
X install "$SIM" "$APP" && echo "install ok"

echo "== 1. 更新なし（サーバーは 204）→ v2 を置く（既定: checkAutomatically=ON_LOAD・launchWaitMs=0）"
server none
head_row
launch_once "置く前"
server "$D/build/ota/v2"
for i in 1 2 3; do launch_once "v2 を置いて $i 回目"; done

echo "== 2. 待つ設定（launchWaitMs=5000。Expo.plist を書き換えて ad-hoc で署名し直し、上書きで入れる）→ v3 を置く"
W="$D/build/rn5-wait.app"; rm -rf "$W"; cp -R "$APP" "$W"
plutil -replace EXUpdatesLaunchWaitMs -integer 5000 "$W/Expo.plist"
codesign --force --deep -s - "$W" >/dev/null 2>&1 && echo "署名し直した: $(codesign --verify --deep --strict "$W" 2>&1 && echo ok)"
X terminate "$SIM" $B >/dev/null 2>&1; X install "$SIM" "$W" && echo "install ok"
server "$D/build/ota/v3"
head_row
for i in 1 2; do launch_once "v3 を置いて $i 回目（待つ 5 秒）"; done
echo "-- 置いた更新が同じまま（サーバーの更新なし）の時の起動"
for i in 1 2; do launch_once "変わらず $i 回目（待つ 5 秒）"; done
echo "-- サーバーを止めた時の起動（待つ 5 秒）"
kill "$SRV" 2>/dev/null; SRV=
launch_once "サーバーなし（待つ 5 秒）"
echo "-- 待たない設定に戻す（元の .app を上書きで入れる）"
X terminate "$SIM" $B >/dev/null 2>&1; X install "$SIM" "$APP" && echo "install ok"

echo "== 3. runtimeVersion の食い違い（サーバーが rv=day88-2 の v4 を、FORCE で押し付ける）"
server "$D/build/ota/v4" day88-2 1
head_row
for i in 1 2 3; do launch_once "rv 違いの v4 を置いて $i 回目"; done

echo "== 4. 壊れた更新（読み込んだ直後に throw）"
server "$D/build/ota/broken"
head_row
for i in 1 2 3 4; do launch_once "壊れた更新を置いて $i 回目"; done
echo "-- クラッシュの報告（snsrn、この段の間）"
find ~/Library/Logs/DiagnosticReports -name 'snsrn*.ips' -mmin -5 2>/dev/null | while read f; do
  python3 -I - "$f" <<'PY'
import json,sys
t=open(sys.argv[1]).read().split('\n',1); j=json.loads(t[1])
print('  ', j.get('captureTime'), j.get('exception',{}).get('type'), j.get('termination',{}).get('indicator'), (j.get('asi') or {}))
PY
done
echo "-- 壊れた更新を下げ、v2 に戻した時"
server "$D/build/ota/v2"
for i in 1 2; do launch_once "v2 に戻して $i 回目"; done

echo "== サーバーへの全要求は build/step5-server.jsonl、出来事は build/step5-events.jsonl"

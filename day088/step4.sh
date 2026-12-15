#!/bin/sh
# day88 ステップ4: 下書きと先頭の行が、終わり方ごとに戻るか（SwiftUI は @SceneStorage、RN は AsyncStorage）。圏外の時の写しと、ログアウトで消えるか
# 前提: SNS を動かし、アプリはログイン済み（refresh を持つ）。build/swift2・build/rn2 にステップ4の .app を入れてある。
#       step3-collect.py を build/step4-events.jsonl に向けて localhost:9988 で動かしておく
# 使い方: cd day088 && sh step4.sh > step4.txt 2>&1
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
EV="$D/build/step4-events.jsonl"
SNS="$D/../products/sns"
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
nap() { perl -e "select(undef,undef,undef,$1)"; }
ev() { python3 -I "$D/step4-ev.py" "$@"; }
field() { python3 -c "import json,sys;e=json.loads(sys.argv[1] or '{}');print(e.get(sys.argv[2],'-'))" "$1" "$2"; }
maestro() { (cd "$D/maestro" && sh ../maestro.sh test "$@" > "$D/build/step4-maestro.log" 2>&1) || { echo "  (Maestro 失敗: $(grep -m1 FAILED "$D/build/step4-maestro.log"))"; }; }
container() { X get_app_container "$SIM" "$1" data; }
# 保存された状態（Saved Application State。SwiftUI の @SceneStorage の実体）の、ファイルの数・最新の時刻・中の draft と topId
saved() { python3 -I "$D/step4-saved.py" "$(container "$1")/Library/Saved Application State"; }
# 保存された状態の draft が $2 になるまで待った秒（$3 秒まで。来なければ「>$3」）
waitsaved() {
  python3 -I - "$(container "$1")/Library/Saved Application State" "$2" "$3" "$D/step4-saved.py" <<'PY'
import subprocess,sys,time
root,text,limit,tool=sys.argv[1],sys.argv[2],float(sys.argv[3]),sys.argv[4]
t0=time.time()
while time.time()-t0<limit:
    if f"draft={text}・" in subprocess.run([sys.executable,"-I",tool,root],capture_output=True,text=True).stdout:
        print(f"{time.time()-t0:.1f}"); sys.exit()
    time.sleep(0.5)
print(f">{limit:.0f}")
PY
}
launch() { X launch "$SIM" "$1" | awk '{print $2}'; }
fresh() { # 起動し直して、戻し終わる（restored）まで待つ。pid を出す
  X terminate "$SIM" "$1" >/dev/null 2>&1; nap 1
  t=$(now); p=$(launch "$1")
  ev wait "$EV" "$2" "$t" restored 90 >/dev/null || echo "  (restored が 90 秒で来ない)" >&2
  echo "$p"
}

# PART=logout で、ログアウトの段だけを流す
[ "${PART:-all}" = logout ] && APPS="" || APPS="swift rn"
for APP in $APPS; do
  [ $APP = swift ] && B=dev.example.snsswift || B=dev.example.snsrn
  echo "== $APP: 下書きを打ち、下へ 18 回はじき、別のアプリを前に出して（裏に回す）から終わらせ、開き直す"
  echo "   kill・term は、裏に回してから、保存された状態に下書きが書かれるまで（30 秒まで）待ってから終わらせる。kill2s は 2 秒で kill -9"
  echo "| 終わり方 | 回 | 打った下書き | 終わらせる前の先頭（番号） | 裏に回してから保存までの秒 | 保存された状態（終わらせる前） | 同（終わらせた後） | 戻った下書き | 戻った先頭（番号） |"
  echo "|---|---|---|---|---|---|---|---|---|"
  for MODE in kill term kill2s; do
    [ $MODE = kill2s ] && ROUNDS="1 2" || ROUNDS="1 2 3"
    for n in $ROUNDS; do
      case $MODE in kill) M=k;; term) M=t;; *) M=s;; esac
      TEXT="下書き$M$n"
      pid=$(fresh $B $APP)
      t=$(now)
      maestro -e APP=$B -e TEXT="$TEXT" draft.yaml
      ev wait "$EV" $APP "$t" draft "draft=$TEXT" 20 >/dev/null || echo "  (下書きの出来事が来ない)"
      maestro -e APP=$B down.yaml
      top=$(ev last "$EV" $APP "$t" top)
      X launch "$SIM" com.apple.Preferences >/dev/null   # ホームに戻すかわりに、別のアプリを前に出す
      if [ $MODE = kill2s ]; then nap 2; ws=-; elif [ $APP = swift ]; then ws=$(waitsaved $B "$TEXT" 30); else nap 5; ws=-; fi
      s1=$(saved $B)
      if [ $MODE = term ]; then X terminate "$SIM" $B >/dev/null; else kill -9 "$pid"; fi
      nap 2
      s2=$(saved $B)
      t1=$(now); launch $B >/dev/null
      r=$(ev wait "$EV" $APP "$t1" restored 90)
      echo "| $MODE | $n | $TEXT | $(field "$top" index) | $ws | $s1 | $s2 | $(field "$r" draft) | $(field "$r" index) |"
    done
  done

  echo "== $APP: 下書きを打った直後（前に出したまま）に kill -9"
  echo "| 回 | 打った下書き | 最後の文字から kill まで（ms） | 保存された状態 | 戻った下書き |"
  echo "|---|---|---|---|---|"
  for n in 1 2; do
    TEXT="直後$n"
    pid=$(fresh $B $APP)
    t=$(now)
    (cd "$D/maestro" && sh ../maestro.sh test -e APP=$B -e TEXT="$TEXT" draft.yaml > "$D/build/step4-maestro-now.log" 2>&1) &
    e=$(ev wait "$EV" $APP "$t" draft "draft=$TEXT" 90)
    kill -9 "$pid"; tk=$(now)
    wait
    nap 2
    s=$(saved $B)
    t1=$(now); launch $B >/dev/null
    r=$(ev wait "$EV" $APP "$t1" restored 90)
    echo "| $n | $TEXT | $(python3 -c "import json,sys;print(int(float(sys.argv[2])-json.loads(sys.argv[1])['t']))" "$e" "$tk") | $s | $(field "$r" draft) |"
  done
done

if [ -n "$APPS" ]; then
echo "== 圏外（SNS の api だけ止める。:8101 と /oauth/token が閉じる）"
(cd "$SNS" && docker compose stop api >/dev/null 2>&1)
nc -z 127.0.0.1 8101 >/dev/null 2>&1 && echo "  8101 はまだ開いている" || echo "  8101 は閉じた"
for APP in swift rn; do
  [ $APP = swift ] && B=dev.example.snsswift || B=dev.example.snsrn
  X terminate "$SIM" $B >/dev/null 2>&1; nap 1
  t=$(now); launch $B >/dev/null
  r=$(ev wait "$EV" $APP "$t" restored 90)
  o=$(ev last "$EV" $APP "$t" offline)
  nap 2
  X io "$SIM" screenshot "$D/step4-offline-$APP.png" >/dev/null 2>&1
  echo "  $APP: 写しを出した=$( [ "$o" = "{}" ] && echo いいえ || echo "はい（$(field "$o" count) 件）")、戻った件数=$(field "$r" count)、写しのファイル $(ls -l "$(container $B)/Library/Caches/timeline.json" 2>/dev/null | awk '{print $5}') バイト"
done
(cd "$SNS" && docker compose start api >/dev/null 2>&1)
for i in $(seq 1 60); do nc -z 127.0.0.1 8101 >/dev/null 2>&1 && break; nap 1; done
nap 3
fi

echo "== ログアウトの後に残るもの"
for APP in swift rn; do
  [ $APP = swift ] && B=dev.example.snsswift || B=dev.example.snsrn
  pid=$(fresh $B $APP)
  maestro -e APP=$B -e TEXT="消える下書き" draft.yaml
  C=$(container $B)
  before="写し $(ls "$C/Library/Caches/timeline.json" >/dev/null 2>&1 && echo あり || echo なし)"
  t=$(now)
  (cd "$D/maestro" && printf 'appId: ${APP}\n---\n- pressKey: Enter\n- tapOn:\n    id: "logout"\n' > "$D/build/logout4.yaml" && sh ../maestro.sh test -e APP=$B "$D/build/logout4.yaml" > "$D/build/step4-maestro.log" 2>&1)
  ev wait "$EV" $APP "$t" logout 30 >/dev/null && lo=来た || lo=来ない
  nap 1
  X launch "$SIM" com.apple.Preferences >/dev/null; nap 5   # 保存された状態を書かせる
  after="写し $(ls "$C/Library/Caches/timeline.json" >/dev/null 2>&1 && echo あり || echo なし)"
  if [ $APP = rn ]; then
    m="$C/Library/Application Support/dev.example.snsrn/RCTAsyncLocalStorage_V1/manifest.json"
    keys=$(python3 -c "import json,sys;print(' '.join(sorted(json.load(open(sys.argv[1])).keys())))" "$m" 2>/dev/null)
    echo "  $APP: logout の出来事 ${lo}、前: ${before}、後: ${after}、AsyncStorage のキー: ${keys:-なし}"
  else
    echo "  $APP: logout の出来事 ${lo}、前: ${before}、後: ${after}、保存された状態: $(saved $B)"
  fi
done
echo "== SplashBoard の画面の写し（アプリを裏に回した時に OS が撮る）"
for B in dev.example.snsswift dev.example.snsrn; do
  echo "  $B: $(find "$(container $B)/Library/SplashBoard/Snapshots" -type f | wc -l | tr -d ' ') ファイル"
done

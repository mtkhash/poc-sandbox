#!/bin/sh
# day88 ステップ5 A: .app の中の文字列を読み、画面の題を署名し直さずに書き換えて、シミュレーターで動くかを見る
# 前提: build/swift2・build/rn2 に Release・ad-hoc 署名の .app（ステップ4までのもの）
# 使い方: cd day088 && sh step5-tamper.sh > build/step5-tamper.txt 2>&1
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
T="$D/build/tamper"
rm -rf "$T"; mkdir -p "$T"
cp -R "$D/build/swift2/Build/Products/Release-iphonesimulator/SnsSwift.app" "$T/swift.app"
cp -R "$D/build/rn2/Build/Products/Release-iphonesimulator/snsrn.app" "$T/rn.app"

echo "== 読める文字列（UTF-8 と UTF-16LE で数える）"
python3 -I - "$T/swift.app/SnsSwift" "$T/rn.app/main.jsbundle" <<'PY'
import sys
words=['localhost:8101','localhost:8100','oauth/token','oauth/authorize','oauth/register','code_verifier','dev.example.sns','いまどうしてる？']
print('| 文字列 | SwiftUI 実行ファイル（utf8/utf16） | RN main.jsbundle（utf8/utf16） |')
print('|---|---|---|')
bs=[open(p,'rb').read() for p in sys.argv[1:]]
for w in words:
    cells=[f"{b.count(w.encode())}/{b.count(w.encode('utf-16le'))}" for b in bs]
    print(f'| {w} | {cells[0]} | {cells[1]} |')
PY
echo "strings -a の行数: swift $(strings -a "$T/swift.app/SnsSwift" | wc -l | tr -d ' ')・rn $(strings -a "$T/rn.app/main.jsbundle" | wc -l | tr -d ' ')"
echo "rn の bundle の先頭: $(file -b "$T/rn.app/main.jsbundle")"

echo "== 書き換える前の codesign --verify"
for a in swift rn; do printf '%s: ' $a; codesign --verify --deep --strict "$T/$a.app" 2>&1 && echo ok; done

echo "== 題を同じバイト数で書き換える"
python3 -I - "$T/swift.app/SnsSwift" "SNS（SwiftUI）" "SNS（TAMPER!）" utf-8 <<'PY'
import sys
p,a,b,enc=sys.argv[1:]
d=open(p,'rb').read(); A=a.encode(enc); B=b.encode(enc)
assert len(A)==len(B) and d.count(A)==1, (len(A),len(B),d.count(A))
open(p,'wb').write(d.replace(A,B)); print('swift: 置き換えた', a, '→', b, f'（{len(A)} バイト、{enc}）')
PY
python3 -I - "$T/rn.app/main.jsbundle" "SNS（React Native）" "SNS（TAMPERED-RN!）" utf-16le <<'PY'
import sys
p,a,b,enc=sys.argv[1:]
d=open(p,'rb').read(); A=a.encode(enc); B=b.encode(enc)
assert len(A)==len(B) and d.count(A)==1, (len(A),len(B),d.count(A))
open(p,'wb').write(d.replace(A,B)); print('rn: 置き換えた', a, '→', b, f'（{len(A)} バイト、{enc}）')
PY

echo "== 書き換えた後の codesign --verify"
for a in swift rn; do printf '%s: ' $a; codesign --verify --deep --strict "$T/$a.app" 2>&1 && echo ok; done

X boot "$SIM" 2>/dev/null; X bootstatus "$SIM" -b >/dev/null 2>&1
sleep 20
for a in swift rn; do
  [ $a = swift ] && B=dev.example.snsswift || B=dev.example.snsrn
  echo "== $a: 入れて起動"
  X terminate "$SIM" "$B" >/dev/null 2>&1
  printf 'install: '; X install "$SIM" "$T/$a.app" 2>&1 && echo ok
  t=$(date '+%Y-%m-%d %H:%M:%S')
  printf 'launch: '; X launch "$SIM" "$B" 2>&1
  sleep 8
  pid=$(X spawn "$SIM" launchctl list 2>/dev/null | grep "UIKitApplication:$B" | awk '{print $1}')
  echo "8 秒後の pid: ${pid:--}"
  X io "$SIM" screenshot "$D/step5-tamper-$a.png" >/dev/null 2>&1
  echo "クラッシュの報告（起動の後）:"
  find ~/Library/Logs/DiagnosticReports -newermt "$t" -name '*.ips' 2>/dev/null | while read f; do
    echo "  $(basename "$f")"; python3 -I - "$f" <<'PY'
import json,sys
t=open(sys.argv[1]).read().split('\n',1)
j=json.loads(t[1])
print('   ', j.get('procName'), j.get('termination'), j.get('exception'))
PY
  done
done

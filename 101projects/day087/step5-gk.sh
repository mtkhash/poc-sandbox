#!/bin/bash
# day87 ステップ5: Gatekeeper と quarantine、署名を外した・中身を書き換えた .app が起動するか。
# ステップ2〜4で作った .app を day087/out5/ に写して試す（$TMPDIR だと WebKit が sandbox の拡張で失敗した。ステップ4）。
# 使い方: bash step5-gk.sh >> step5.txt（SNS :8100 が動いている前提）
set -u
cd "$(dirname "$0")"
OUT="$PWD/out5"
E_SRC="electron/dist/mac-arm64/SNS Electron.app"
T_SRC="tauri/src-tauri/target/release/bundle/macos/SNS Tauri.app"
rm -rf "$OUT"; mkdir -p "$OUT"

# 写す（ditto は拡張属性と署名をそのまま写す）
copy() { ditto "$1" "$OUT/$2"; xattr -dr com.apple.quarantine "$OUT/$2" 2>/dev/null; }

# open して 5 秒後に、その .app の実行ファイルのプロセスがいるか。いれば PID で止める
try_open() {
  local app="$1" exe
  exe="$app/Contents/MacOS/$(/usr/libexec/PlistBuddy -c 'Print CFBundleExecutable' "$app/Contents/Info.plist")"
  local since; since=$(date '+%Y-%m-%d %H:%M:%S')
  open -n "$app" 2>&1 | sed 's/^/  open: /'
  sleep 5
  local pids; pids=$(pgrep -f "^$exe" | tr '\n' ' ')
  if [ -n "$pids" ]; then echo "  プロセス: いる（PID ${pids}）"; else echo "  プロセス: いない"; fi
  # ログ: Gatekeeper（syspolicyd）・署名の照合（kernel・amfid）・クラッシュの報告
  log show --start "$since" --style compact \
    --predicate '(process == "syspolicyd" OR process == "kernel" OR process == "amfid" OR process == "XprotectService" OR process == "CoreServicesUIAgent") AND (eventMessage CONTAINS[c] "day87" OR eventMessage CONTAINS[c] "SNS " OR eventMessage CONTAINS[c] "SNS%20" OR eventMessage CONTAINS[c] "Code Signature" OR eventMessage CONTAINS[c] "CODE SIGNING" OR eventMessage CONTAINS[c] "GK " OR eventMessage CONTAINS[c] "Gatekeeper" OR eventMessage CONTAINS[c] "quarantine" OR eventMessage CONTAINS[c] "notar" OR eventMessage CONTAINS[c] "unsigned" OR eventMessage CONTAINS[c] "adhoc")' \
    2>/dev/null | grep -v '^Timestamp' | cut -c1-400 | head -25 | sed 's/^/  log: /'
  ls -t ~/Library/Logs/DiagnosticReports 2>/dev/null | grep -i -E "day87|SNS" | head -2 | sed 's/^/  クラッシュの報告: /'
  [ -n "$pids" ] && kill $pids 2>/dev/null
  sleep 1
}

spctl_of() { spctl --assess --type execute -vv "$1" 2>&1 | sed 's/^/  spctl: /'; }
verify_of() { codesign --verify --deep --strict -v "$1" 2>&1 | sed 's/^/  codesign --verify: /'; }

for kind in E T; do
  if [ $kind = E ]; then src="$E_SRC"; name="Electron"; else src="$T_SRC"; name="Tauri"; fi

  echo "## (a) $name: quarantine なし"
  copy "$src" "$name-a.app"
  xattr "$OUT/$name-a.app" | sed 's/^/  xattr: /'
  spctl_of "$OUT/$name-a.app"
  try_open "$OUT/$name-a.app"

  echo "## (b) $name: quarantine あり（ダウンロードの代わり）"
  copy "$src" "$name-b.app"
  xattr -w com.apple.quarantine "0081;$(printf %x "$(date +%s)");Safari;" "$OUT/$name-b.app"
  xattr -p com.apple.quarantine "$OUT/$name-b.app" | sed 's/^/  quarantine: /'
  spctl_of "$OUT/$name-b.app"
  try_open "$OUT/$name-b.app"
done

echo "## (c) Tauri: 署名を外した（quarantine なし）"
copy "$T_SRC" "Tauri-c.app"
codesign --remove-signature "$OUT/Tauri-c.app/Contents/MacOS/day87-tauri" 2>&1 | sed 's/^/  remove-signature: /'
rm -rf "$OUT/Tauri-c.app/Contents/_CodeSignature"
codesign -dv "$OUT/Tauri-c.app" 2>&1 | sed 's/^/  codesign -dv: /'
spctl_of "$OUT/Tauri-c.app"
try_open "$OUT/Tauri-c.app"

echo "## (d) Electron: app.asar の JS を同じ長さで書き換えた（quarantine なし）"
copy "$E_SRC" "Electron-d.app"
ASAR="$OUT/Electron-d.app/Contents/Resources/app.asar"
# 読み込みの終わりに書く印を String(Date.now()) から "TAMPE"+Date.now() に変える（どちらも 18 バイト）
python3 - "$ASAR" <<'PY'
import sys
p = sys.argv[1]
d = open(p, "rb").read()
a, b = b'String(Date.now())', b'"TAMPE"+Date.now()'
assert len(a) == len(b) and d.count(a) == 1
open(p, "wb").write(d.replace(a, b))
print(f"  書き換え: {a.decode()} -> {b.decode()}（{len(d)} バイトのまま）")
PY
verify_of "$OUT/Electron-d.app"
spctl_of "$OUT/Electron-d.app"
MARK="$OUT/electron-d.loaded"; rm -f "$MARK"
EXE="$OUT/Electron-d.app/Contents/MacOS/SNS Electron"
DAY87_LOADED_FILE="$MARK" "$EXE" >/dev/null 2>&1 &
PID=$!
for _ in $(seq 1 20); do [ -s "$MARK" ] && break; sleep 0.5; done
if kill -0 $PID 2>/dev/null; then echo "  プロセス: いる（PID ${PID}）"; else echo "  プロセス: いない"; fi
echo "  印のファイル: $(cat "$MARK" 2>/dev/null || echo なし)"
kill $PID 2>/dev/null; sleep 1
echo "  open でも:"
try_open "$OUT/Electron-d.app"

echo "## (e) Tauri: 実行ファイルの文字列の1バイトを書き換えた（quarantine なし）"
copy "$T_SRC" "Tauri-e.app"
python3 - "$OUT/Tauri-e.app/Contents/MacOS/day87-tauri" <<'PY'
import sys
p = sys.argv[1]
d = bytearray(open(p, "rb").read())
key = "tauri の起動に失敗".encode()
i = d.find(key)
assert i >= 0
d[i] = ord("T")  # t -> T
open(p, "wb").write(d)
print(f"  書き換え: オフセット {i} の 't' を 'T' に（{len(d)} バイトのまま）")
PY
verify_of "$OUT/Tauri-e.app"
spctl_of "$OUT/Tauri-e.app"
try_open "$OUT/Tauri-e.app"

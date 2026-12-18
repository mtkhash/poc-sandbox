#!/bin/bash
# day87 ステップ5 (h): Tauri の updater。鍵 A で 0.1.0 を作って入れ、0.2.0 を鍵 A（正しい）と鍵 B（別の鍵）で署名して配る。
# 鍵は tauri/keys/（gitignore 済み。コミットしない）。updater の設定は --config で渡し、tauri.conf.json は変えない。
# 使い方: bash step5-tauri.sh build   … 鍵を作り、0.1.0 と 0.2.0 を作る
#         bash step5-tauri.sh test    … 正しい鍵・別の鍵の更新を試す（>> step5.txt）
set -eu
cd "$(dirname "$0")"
D="$PWD"; OUT="$D/out5"; KEYS="$D/tauri/keys"
BUNDLE="$D/tauri/src-tauri/target/release/bundle/macos"
export PATH="/opt/homebrew/opt/rustup/bin:$PATH"
mkdir -p "$OUT" "$KEYS"

conf() { # $1 = version
  python3 -c '
import json, sys
print(json.dumps({"version": sys.argv[1], "bundle": {"createUpdaterArtifacts": True},
  "plugins": {"updater": {"pubkey": open(sys.argv[2]).read().strip(),
    "endpoints": ["http://127.0.0.1:8787/tauri/latest.json"], "dangerousInsecureTransportProtocol": True}}}))' "$1" "$KEYS/a.key.pub"
}

if [ "${1:-}" = build ]; then
  (cd tauri && npx tauri signer generate --ci -p "" -f -w "$KEYS/a.key" >/dev/null && npx tauri signer generate --ci -p "" -f -w "$KEYS/b.key" >/dev/null)
  export TAURI_SIGNING_PRIVATE_KEY="$(cat "$KEYS/a.key")" TAURI_SIGNING_PRIVATE_KEY_PASSWORD=""
  for v in 0.1.0 0.2.0; do
    s=$(date +%s)
    (cd tauri && npx tauri build --bundles app --config "$(conf $v)" > "$OUT/tauri-build-$v.log" 2>&1) || { echo "build $v 失敗"; tail -20 "$OUT/tauri-build-$v.log"; exit 1; }
    echo "build $v: $(( $(date +%s) - s )) 秒"
    if [ $v = 0.1.0 ]; then rm -rf "$OUT/Tauri-h-0.1.0.app"; ditto "$BUNDLE/SNS Tauri.app" "$OUT/Tauri-h-0.1.0.app"; fi
  done
  cp "$BUNDLE/SNS Tauri.app.tar.gz" "$OUT/tauri-0.2.0-a.app.tar.gz"
  cp "$BUNDLE/SNS Tauri.app.tar.gz.sig" "$OUT/tauri-0.2.0-a.app.tar.gz.sig"
  # 同じ中身を、別の鍵 B で署名し直す
  cp "$BUNDLE/SNS Tauri.app.tar.gz" "$OUT/tauri-0.2.0-b.app.tar.gz"
  (cd tauri && env -u TAURI_SIGNING_PRIVATE_KEY -u TAURI_SIGNING_PRIVATE_KEY_PASSWORD npx tauri signer sign -f "$KEYS/b.key" -p "" "$OUT/tauri-0.2.0-b.app.tar.gz" >/dev/null)
  ls -l "$OUT"/tauri-0.2.0-*
  exit 0
fi

latest() { # $1 = a か b
  python3 -c '
import json, sys
print(json.dumps({"version": "0.2.0", "notes": "day87", "pub_date": "2026-12-14T00:00:00Z",
  "platforms": {"darwin-aarch64": {"signature": open(sys.argv[1]).read().strip(), "url": "http://127.0.0.1:8787/tauri/app.tar.gz"}}}))' "$OUT/tauri-0.2.0-$1.app.tar.gz.sig" > "$OUT/latest-$1.json"
}

for k in a b; do
  if [ $k = a ]; then echo "## (h)(1) 正しい鍵 A で署名した 0.2.0"; else echo "## (h)(2) 別の鍵 B で署名した 0.2.0"; fi
  latest $k
  APP="$OUT/Tauri-h-$k.app"; rm -rf "$APP"; ditto "$OUT/Tauri-h-0.1.0.app" "$APP"
  echo "  入れた版: $(/usr/libexec/PlistBuddy -c 'Print CFBundleShortVersionString' "$APP/Contents/Info.plist")"
  DAY87_T_JSON="$OUT/latest-$k.json" DAY87_T_TGZ="$OUT/tauri-0.2.0-$k.app.tar.gz" node step5-update-server.mjs > "$OUT/server-$k.log" 2>&1 &
  SP=$!; sleep 1
  LOG="$OUT/t-update-$k.log"; rm -f "$LOG"
  DAY87_UPDATE_LOG="$LOG" "$APP/Contents/MacOS/day87-tauri" > "$OUT/t-stdout-$k.log" 2>&1 &
  AP=$!
  for _ in $(seq 1 60); do grep -q -E "installed|error|no update" "$LOG" 2>/dev/null && break; sleep 1; done
  sleep 1
  kill $AP 2>/dev/null || true; kill $SP 2>/dev/null || true; sleep 1
  sed 's/^/  updater: /' "$LOG" 2>/dev/null || echo "  updater: ログなし"
  grep -v listening "$OUT/server-$k.log" | sed 's/^/  サーバー: /'
  echo "  更新の後の版（Info.plist）: $(/usr/libexec/PlistBuddy -c 'Print CFBundleShortVersionString' "$APP/Contents/Info.plist")"
  codesign -dv "$APP" 2>&1 | grep -E "Signature|flags" | sed 's/^/  codesign -dv: /'
done

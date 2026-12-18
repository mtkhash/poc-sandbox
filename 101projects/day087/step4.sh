#!/bin/sh
# day87 ステップ4: shell のウィンドウの中のログイン・画面から裏側を呼ぶ境界（Electron・Tauri）と、PWA の口。SNS（:8100）が動いている前提
# Tauri は許可表を変えて2つ作る: remote なし（--config でウィンドウの許可を差し替える）と、remote あり（capabilities/default.json のまま）
set -e
cd "$(dirname "$0")"
# $TMPDIR（/var/folders/…/T）に置くと、WebKit が sandbox_extension_issue_file_to_process failed で止まり、ページが読み込まれなかった
OUT="$PWD/tauri/out"
rm -rf "$OUT" && mkdir -p "$OUT"
APP="tauri/src-tauri/target/release/bundle/macos/SNS Tauri.app"
export PATH=/opt/homebrew/opt/rustup/bin:$PATH
(cd electron && npx electron-builder --mac dir --arm64 >/dev/null)
(cd tauri && npx tauri build --bundles app --config '{"app":{"security":{"capabilities":[{"identifier":"no-remote","windows":["main"],"permissions":["core:default"]}]}}}' >/dev/null 2>&1)
cp -R "$APP" "$OUT/noremote.app"
(cd tauri && npx tauri build --bundles app >/dev/null 2>&1)
cp -R "$APP" "$OUT/remote.app"
# shell の保存データ（Cookie・WebKit の店）を消してから測る。WKWebView の Cookie は ~/Library/HTTPStorages/<ID>.binarycookies にある。前の回のログインが残ると / が /login へ移らない
clean() {
  rm -rf "$HOME/Library/Application Support/SNS Electron" "$HOME/Library/Application Support/dev.mtkhash.day87.tauri" \
    "$HOME/Library/WebKit/dev.mtkhash.day87.tauri" "$HOME/Library/Caches/dev.mtkhash.day87.tauri" \
    "$HOME/Library/HTTPStorages/dev.mtkhash.day87.tauri" "$HOME/Library/HTTPStorages/dev.mtkhash.day87.tauri.binarycookies"
}
clean
node step4.mjs "$OUT/noremote.app" "$OUT/remote.app" > step4.txt
clean
rm -rf "$OUT"

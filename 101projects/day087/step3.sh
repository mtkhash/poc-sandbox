#!/bin/sh
# day87 ステップ3: 起動の速さとメモリ（Electron・Tauri・PWA の Chrome）。SNS（:8100）が動いている前提
# shell を作り直してから（読み込みの終わりを DAY87_LOADED_FILE に書く版）、step3.mjs で測る
set -e
cd "$(dirname "$0")"
TMP="${TMPDIR:-/tmp}/day87-step3"
(cd electron && npx electron-builder --mac dir --arm64 >/dev/null)
(cd tauri && PATH=/opt/homebrew/opt/rustup/bin:$PATH npx tauri build --bundles app >/dev/null)
node step3.mjs "$TMP" > step3.txt

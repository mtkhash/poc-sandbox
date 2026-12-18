#!/bin/bash
# day87 ステップ2: SNS の shell を Tauri と Electron で作り、ビルドの時間と大きさを測る。
# 初回の値は、~/.cargo（crate）と ~/Library/Caches/electron（Electron の本体）が空の時のもの
# 使い方: bash step2.sh > step2.txt 2> step2.log
set -u
cd "$(dirname "$0")"
export PATH="/opt/homebrew/opt/rustup/bin:$PATH"
now() { python3 -c 'import time; print(f"{time.time():.1f}")'; }
t() { local label=$1; shift; local s=$(now); "$@" >&2; local rc=$?; local e=$(now); echo "| $label | $(python3 -c "print(f'{$e-$s:.1f}')") 秒 | rc=$rc |"; }

echo "## 版"
echo "rustc: $(rustc --version)"
echo "node: $(node -v)"

echo
echo "## ビルドの時間"
echo "| 何を | 時間 | 終了コード |"
echo "|---|---|---|"
# Electron: 本体のダウンロード（npm install の postinstall）とビルドを分ける
t "electron: npm install（初回）" bash -c "cd electron && npm install --no-audit --no-fund"
t "electron: electron-builder（1回目）" bash -c "cd electron && npm run build"
t "electron: electron-builder（2回目）" bash -c "cd electron && npm run build"
# Tauri: crate のダウンロード（cargo fetch）と、コンパイル + 束ね（tauri build）を分ける
t "tauri: cargo fetch（crate のダウンロード）" bash -c "cd tauri/src-tauri && cargo fetch"
t "tauri: tauri build（1回目、コンパイル + 束ね）" bash -c "cd tauri && npx tauri build 2>&1 | tee ../step2-tauri-build1.log"
t "tauri: tauri build（2回目）" bash -c "cd tauri && npx tauri build"
echo
echo "tauri の 1回目に Compiling した crate の数: $(grep -c '^ *Compiling ' step2-tauri-build1.log)"
echo "Cargo.lock の package の数: $(grep -c '^\[\[package\]\]' tauri/src-tauri/Cargo.lock)"

EAPP="electron/dist/mac-arm64/SNS Electron.app"
TAPP="tauri/src-tauri/target/release/bundle/macos/SNS Tauri.app"
echo
echo "## 大きさ"
echo "| 物 | 大きさ |"
echo "|---|---|"
echo "| Electron .app（du -sk） | $(du -sk "$EAPP" | cut -f1) KB |"
echo "| Electron Framework.framework（du -sk） | $(du -sk "$EAPP/Contents/Frameworks/Electron Framework.framework" | cut -f1) KB |"
for f in electron/dist/*.dmg; do echo "| Electron .dmg $(basename "$f") | $(stat -f %z "$f") バイト |"; done
echo "| Tauri .app（du -sk） | $(du -sk "$TAPP" | cut -f1) KB |"
for f in "$TAPP"/Contents/MacOS/*; do echo "| Tauri 実行ファイル $(basename "$f") | $(stat -f %z "$f") バイト |"; done
for f in tauri/src-tauri/target/release/bundle/dmg/*.dmg; do echo "| Tauri .dmg $(basename "$f") | $(stat -f %z "$f") バイト |"; done

echo
echo "## Electron の .app の大きいもの（du -k の上位 10）"
du -k "$EAPP" | sort -rn | head -10 | sed "s|$EAPP|.app|"
echo
echo "## Tauri の .app の全ファイル（バイト）"
(cd "$TAPP" && find . -type f -exec stat -f '%z %N' {} \;)

echo
echo "## codesign -dv"
for a in "$EAPP" "$TAPP"; do echo "### $(basename "$a")"; codesign -dv "$a" 2>&1 | grep -E 'Identifier|Format|CodeDirectory|Signature|TeamIdentifier|Runtime'; done

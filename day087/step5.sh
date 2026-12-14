#!/bin/bash
# day87 ステップ5: 署名・Gatekeeper・更新の届き方。SNS（:8100）が動いている前提。結果は step5.txt
#   (a)〜(e) step5-gk.sh       quarantine の有無・署名を外す・中身を書き換えた .app を open する（out5/ に写して試す）
#   (f)      step5-pwa.mjs     sw.js を v3 にして web を作り直し、SW の入れ替わりを見る（最後に v2 に戻す）
#   (g)      下の Electron     ad-hoc の 0.1.0 に、ad-hoc の 0.2.0 の zip を autoUpdater で配る
#   (h)      step5-tauri.sh    updater の鍵 A・B で署名した 0.2.0 を配る
set -eu
cd "$(dirname "$0")"
bash step5-gk.sh > step5.txt
node step5-pwa.mjs >> step5.txt

# (g) Electron（day87 ステップ5）
(cd electron && npx electron-builder --mac dir --arm64 >/dev/null && npx electron-builder --mac zip --arm64 -c.extraMetadata.version=0.2.0 -c.directories.output=dist-0.2.0 >/dev/null)
rm -rf out5/Electron-g.app && ditto "electron/dist/mac-arm64/SNS Electron.app" out5/Electron-g.app
DAY87_E_ZIP="$PWD/electron/dist-0.2.0/SNS Electron-0.2.0-arm64-mac.zip" node step5-update-server.mjs > out5/server.log 2>&1 & SP=$!
sleep 1
DAY87_UPDATE_FEED=http://127.0.0.1:8787/electron/update DAY87_UPDATE_LOG="$PWD/out5/e-update.log" "out5/Electron-g.app/Contents/MacOS/SNS Electron" > out5/e-stdout.log 2>&1 & AP=$!
sleep 25; kill $AP $SP
{ echo "## (g) Electron の autoUpdater"; cat out5/e-update.log out5/server.log; grep "Download completed" out5/e-stdout.log; } >> step5.txt

bash step5-tauri.sh build
bash step5-tauri.sh test >> step5.txt

#!/bin/sh
# day87 ステップ6: 入れ方（Homebrew の cask・.pkg）と、使った後・消した後に残るもの。SNS（:8100）が動いている前提
# 手で順に流した手順をまとめたもの。値は step6.txt。Gatekeeper のダイアログが出たら押さない
#   使うもの: ステップ2の Tauri の .dmg（0.1.0）、ステップ5で写した out5/Tauri-a.app（今のコード・同じ ID）、Electron の dist の .app
set -e
cd "$(dirname "$0")"
OUT="$PWD/out6"
DMG="tauri/src-tauri/target/release/bundle/dmg/SNS Tauri_0.1.0_aarch64.dmg"
export HOMEBREW_NO_AUTO_UPDATE=1
mkdir -p "$OUT/Applications"
cp "$DMG" "$OUT/sns-tauri-0.1.0.dmg"

# 1. 自作の tap に cask を置き（url は手元の dmg、sha256 と zap も書く）、--appdir を out6 に向けて入れる
brew tap-new --no-git day87local/day87 >/dev/null
TAP="$(brew --repository)/Library/Taps/day87local/homebrew-day87"
mkdir -p "$TAP/Casks"
sed -e "s#^  sha256 .*#  sha256 \"$(shasum -a 256 "$OUT/sns-tauri-0.1.0.dmg" | cut -d' ' -f1)\"#" \
    -e "s#^  url .*#  url \"file://$OUT/sns-tauri-0.1.0.dmg\"#" step6-sns-tauri.rb > "$TAP/Casks/sns-tauri.rb"
brew install --cask --appdir="$OUT/Applications" day87local/day87/sns-tauri
xattr -l "$OUT/Applications/SNS Tauri.app"
spctl --assess --type execute -vv "$OUT/Applications/SNS Tauri.app" || true
open "$OUT/Applications/SNS Tauri.app"; sleep 6
ps -axo pid,stat,command | grep "[d]ay87-tauri" || echo "プロセスなし"
brew install --cask --no-quarantine day87local/day87/sns-tauri || true   # Homebrew 7.0.21 は invalid option

# 2. 使う前に空なことを確かめ、両方を一度使う（ログインして閉じる）。Tauri は同じ ID の out5/Tauri-a.app（実験用の口あり）で使う
sh step6-find.sh electron; sh step6-find.sh tauri
cp -R "electron/dist/mac-arm64/SNS Electron.app" "$OUT/SNS Electron.app"
node step6-use.mjs "$OUT/SNS Electron.app" "$PWD/out5/Tauri-a.app"
sh step6-find.sh electron; sh step6-find.sh tauri

# 3. .app を消す: Electron は写しを消す、Tauri は brew uninstall --cask（--zap なし）。その後、入れ直して --zap
rm -rf "$OUT/SNS Electron.app"
brew uninstall --cask day87local/day87/sns-tauri
sh step6-find.sh electron; sh step6-find.sh tauri
brew install --cask --appdir="$OUT/Applications" day87local/day87/sns-tauri
brew uninstall --cask --zap day87local/day87/sns-tauri
sh step6-find.sh tauri

# 4. rustup（keg-only の formula）の置き場所
brew info rustup | head -12
ls -l /opt/homebrew/opt/rustup
ls -l /opt/homebrew/bin | grep -E " (cargo|rustc|rustup)( |$)" || true
brew deps --tree rustup

# 5. .pkg を作り、中身を見て、管理者なしで入れる（CurrentUserHomeDirectory → ~/Applications）。受領を忘れさせても .app は残る
cp -R out5/Tauri-a.app "$OUT/SNS Tauri.app"
pkgbuild --component "$OUT/SNS Tauri.app" --identifier dev.mtkhash.day87.tauri.pkg --version 0.1.0 --install-location /Applications "$OUT/sns-tauri-0.1.0.pkg"
pkgutil --payload-files "$OUT/sns-tauri-0.1.0.pkg"
pkgutil --expand "$OUT/sns-tauri-0.1.0.pkg" "$OUT/pkg-expanded" && cat "$OUT/pkg-expanded/PackageInfo"
installer -pkg "$OUT/sns-tauri-0.1.0.pkg" -target CurrentUserHomeDirectory
pkgutil --files dev.mtkhash.day87.tauri.pkg --volume "$HOME"
pkgutil --forget dev.mtkhash.day87.tauri.pkg --volume "$HOME"
ls -d "$HOME/Applications/SNS Tauri.app"

# 後片付け（--zap はゴミ箱へ移すだけ。ゴミ箱は手で空にする）
rm -rf "$HOME/Applications/SNS Tauri.app" "$HOME/Library/Application Support/SNS Electron" "$HOME/Library/Preferences/dev.mtkhash.day87.electron.plist"
brew untap day87local/day87
rm -rf "$OUT"

#!/bin/sh
# day88 ステップ1: SwiftUI と React Native（Expo）の最小アプリを、何もない所から Release でビルドし、時間と .app の大きさを測る
# 使い方: cd day088 && sh step1.sh > step1.txt 2>&1
set -eu
export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
D=$(cd "$(dirname "$0")" && pwd)
B="$D/build"
SIM=47026C1E-6D3B-4A8E-A31A-55AF86907A9E   # iPhone 17（iOS 27.2）

t() { # 名前 コマンド…: 秒数を出す
  name=$1; shift
  s=$(perl -MTime::HiRes=time -e 'printf "%.1f", time')
  "$@" > "$B/log-$name.txt" 2>&1 || { echo "FAIL $name"; tail -30 "$B/log-$name.txt"; exit 1; }
  e=$(perl -MTime::HiRes=time -e 'printf "%.1f", time')
  echo "time $name $(echo "$e - $s" | bc) 秒"
}

breakdown() { # .app
  app=$1
  echo "size $(basename "$app") $(du -sk "$app" | cut -f1) KB"
  echo "  上位（KB）:"
  (cd "$app" && du -sk * Frameworks/* 2>/dev/null | sort -rn | head -12 | sed 's/^/    /')
}

rm -rf "$B" && mkdir -p "$B"

echo "== 版"
xcodebuild -version | tr '\n' ' '; echo
swift --version 2>&1 | head -1
echo "xcodegen $(xcodegen --version)"
echo "cocoapods $(pod --version)"
echo "node $(node -v)"

echo "== SwiftUI"
cd "$D/swift"
xcodegen generate --quiet
t swift-resolve xcodebuild -resolvePackageDependencies -project SnsSwift.xcodeproj -scheme SnsSwift \
  -clonedSourcePackagesDirPath "$B/swift-spm" -skipPackagePluginValidation
# -arch arm64 だと、生成プラグインの道具（Mac で動く）までシミュレーター向けにビルドして落ちるので、-destination で指す
swb() { xcodebuild -project SnsSwift.xcodeproj -scheme SnsSwift -configuration Release -destination 'generic/platform=iOS Simulator' \
  ARCHS=arm64 ONLY_ACTIVE_ARCH=YES -derivedDataPath "$B/swift" -clonedSourcePackagesDirPath "$B/swift-spm" \
  -skipPackagePluginValidation -skipMacroValidation CODE_SIGNING_ALLOWED=NO build; }
t swift-build1 swb
t swift-build2 swb
SAPP="$B/swift/Build/Products/Release-iphonesimulator/SnsSwift.app"
breakdown "$SAPP"
echo "  実行ファイル $(stat -f %z "$SAPP/SnsSwift") バイト"
size -m "$SAPP/SnsSwift" | grep -E "Segment __TEXT|Segment __DATA|total" | head -5 | sed 's/^/  /'
echo "  生成したコードの行数:"
find "$B/swift" -path '*OpenAPIGenerator*' -name '*.swift' -exec wc -l {} + | sed 's/^/    /'
echo "  SPM のパッケージ: $(ls "$B/swift-spm/checkouts" | tr '\n' ' ')"
grep -A3 '"swift-openapi-generator"' SnsSwift.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved | grep version | sed 's/^ */  generator /'

echo "== React Native（Expo）"
cd "$D/rn"
rm -rf node_modules ios
t rn-npm-install npm install
t rn-openapi-ts npx -y openapi-typescript@7.13.0 src/api/openapi.yaml -o src/api/schema.d.ts
t rn-prebuild env CI=1 npx expo prebuild -p ios --no-install
t rn-pod-install sh -c 'cd ios && pod install'
WS=$(ls -d ios/*.xcworkspace)
SCHEME=$(basename "$WS" .xcworkspace)
rnb() { xcodebuild -workspace "$WS" -scheme "$SCHEME" -configuration Release -destination 'generic/platform=iOS Simulator' \
  ARCHS=arm64 ONLY_ACTIVE_ARCH=YES -derivedDataPath "$B/rn" CODE_SIGNING_ALLOWED=NO build; }
t rn-build1 rnb
t rn-build2 rnb
RAPP=$(ls -d "$B/rn/Build/Products/Release-iphonesimulator/"*.app)
breakdown "$RAPP"
echo "  実行ファイル $(stat -f %z "$RAPP/$SCHEME") バイト"
size -m "$RAPP/$SCHEME" | grep -E "Segment __TEXT|Segment __DATA|total" | head -5 | sed 's/^/  /'
echo "  main.jsbundle: $(ls -l "$RAPP/main.jsbundle" | awk '{print $5}') バイト、形式: $(file -b "$RAPP/main.jsbundle" | cut -c1-60)"
echo "  schema.d.ts: $(wc -l < src/api/schema.d.ts) 行"
echo "  版: expo $(node -p 'require("expo/package.json").version') / react-native $(node -p 'require("react-native/package.json").version') / hermes $(grep -E '^  - hermes-engine' ios/Podfile.lock | head -1)"
echo "  Pod の数: $(grep -c '^  - ' ios/Podfile.lock)"

echo "== 手元に取られた容量（KB）"
du -sk "$D/rn/node_modules" "$D/rn/ios/Pods" ~/Library/Caches/CocoaPods "$B/swift-spm" "$B/swift" "$B/rn" 2>/dev/null

echo "== シミュレーター"
xcrun simctl boot $SIM 2>/dev/null || true
xcrun simctl bootstatus $SIM -b > /dev/null
for pair in "$SAPP:dev.example.snsswift:step1-swift.png" "$RAPP:dev.example.snsrn:step1-rn.png"; do
  app=${pair%%:*}; rest=${pair#*:}; id=${rest%%:*}; png=${rest#*:}
  xcrun simctl install $SIM "$app"
  xcrun simctl launch $SIM "$id"
  sleep 6
  pid=$(xcrun simctl spawn $SIM launchctl list | awk -v id="$id" '$3 ~ id {print $1}')
  echo "  $id: 6 秒後の pid=$pid"
  xcrun simctl io $SIM screenshot "$D/$png" > /dev/null 2>&1
  xcrun simctl terminate $SIM "$id" || true
done
xcrun simctl shutdown $SIM

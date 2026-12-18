#!/bin/sh
# day88 ステップ6: 署名に要るもの。
#  (i)  aps-environment を entitlements に入れた ad-hoc 署名（Swift）／外した RN で、device token が取れるか
#  (ii) 実機向けのビルド（アカウントなし）のエラーの文言
#  (iii) つながっている実機
# 使い方: cd day088 && sh step6-sign.sh > build/step6-sign.txt 2>&1（受け口 step3-collect.py が build/step6-events.jsonl に書いている前提）
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
DEV=/Applications/Xcode.app/Contents/Developer
X() { DEVELOPER_DIR=$DEV xcrun simctl "$@"; }
now() { python3 -c 'import time;print(int(time.time()*1000))'; }
EV="$D/build/step6-events.jsonl"
ents() { DEVELOPER_DIR=$DEV xcrun segedit "$1" -extract __TEXT __entitlements /dev/stdout 2>/dev/null | plutil -convert json -o - - 2>/dev/null; }
apns() { # $1 = app, $2 = t0
  python3 -I - "$EV" "$1" "$2" <<'PY'
import json,sys
ev,app,t0=sys.argv[1],sys.argv[2],float(sys.argv[3])
for l in open(ev):
    e=json.loads(l)
    if e['app']==app and e['t']>=t0 and e['ev'] in ('notif_auth','apns_token','apns_error','expo_token','expo_token_error'):
        print('  ',e['ev'],{k:v for k,v in e.items() if k not in ('app','ev','t','recv','sinceStart')})
PY
}
swb() { DEVELOPER_DIR=$DEV xcodebuild -project "$D/swift/SnsSwift.xcodeproj" -scheme SnsSwift -configuration Release \
  -destination 'generic/platform=iOS Simulator' ARCHS=arm64 ONLY_ACTIVE_ARCH=YES -derivedDataPath "$D/build/swift2" \
  -clonedSourcePackagesDirPath "$D/build/swift-spm" -skipPackagePluginValidation -skipMacroValidation "$@" build; }
SWAPP="$D/build/swift2/Build/Products/Release-iphonesimulator/SnsSwift.app"
RNAPP="$D/build/rn5/Build/Products/Release-iphonesimulator/snsrn.app"

echo "== (i-a) Swift に aps-environment=development を入れて ad-hoc 署名"
s=$(date +%s); swb CODE_SIGN_ENTITLEMENTS="$D/swift/SnsSwift-aps.entitlements" > "$D/build/log-swift-step6-aps.txt" 2>&1
echo "build exit $? $(( $(date +%s)-s ))s"
echo "シミュレーター用の entitlements（__TEXT,__entitlements）: $(ents "$SWAPP/SnsSwift")"
echo "codesign: $(codesign --verify --strict "$SWAPP" 2>&1 && echo ok)"
X terminate "$SIM" dev.example.snsswift >/dev/null 2>&1
X install "$SIM" "$SWAPP" && echo "install ok"
t0=$(now); X launch "$SIM" dev.example.snsswift; sleep 20
apns swift "$t0"

echo "== (i-b) RN から aps-environment を外す（expo-notifications の plugin が足したもの）"
cp "$D/rn/ios/snsrn/snsrn.entitlements" "$D/build/snsrn-aps.entitlements"
printf '<?xml version="1.0" encoding="UTF-8"?>\n<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">\n<plist version="1.0"><dict/></plist>\n' > "$D/rn/ios/snsrn/snsrn.entitlements"
s=$(date +%s); (cd "$D/rn" && DEVELOPER_DIR=$DEV xcodebuild -workspace ios/snsrn.xcworkspace -scheme snsrn -configuration Release \
  -destination 'generic/platform=iOS Simulator' ARCHS=arm64 ONLY_ACTIVE_ARCH=YES -derivedDataPath ../build/rn5 \
  CODE_SIGN_IDENTITY=- CODE_SIGN_STYLE=Manual build > ../build/log-rn-step6-noaps.txt 2>&1)
echo "build exit $? $(( $(date +%s)-s ))s"
cp "$D/build/snsrn-aps.entitlements" "$D/rn/ios/snsrn/snsrn.entitlements"
echo "シミュレーター用の entitlements: $(ents "$RNAPP/snsrn")"
X terminate "$SIM" dev.example.snsrn >/dev/null 2>&1
X install "$SIM" "$RNAPP" && echo "install ok"
t0=$(now); X launch "$SIM" dev.example.snsrn; sleep 20
apns rn "$t0"

echo "== (ii) 実機向け（generic/platform=iOS）のビルド"
echo "-- Automatic・-allowProvisioningUpdates（Xcode にアカウントなし）"
DEVELOPER_DIR=$DEV xcodebuild -project "$D/swift/SnsSwift.xcodeproj" -scheme SnsSwift -configuration Release -destination 'generic/platform=iOS' \
  -derivedDataPath "$D/build/swift-device" -clonedSourcePackagesDirPath "$D/build/swift-spm" -skipPackagePluginValidation -skipMacroValidation \
  -allowProvisioningUpdates CODE_SIGN_STYLE=Automatic CODE_SIGN_IDENTITY="Apple Development" build > "$D/build/log-swift-step6-device.txt" 2>&1
echo "exit $?"; grep -E "error:" "$D/build/log-swift-step6-device.txt" | sort -u | head -5
echo "-- 同じく aps-environment あり"
DEVELOPER_DIR=$DEV xcodebuild -project "$D/swift/SnsSwift.xcodeproj" -scheme SnsSwift -configuration Release -destination 'generic/platform=iOS' \
  -derivedDataPath "$D/build/swift-device" -clonedSourcePackagesDirPath "$D/build/swift-spm" -skipPackagePluginValidation -skipMacroValidation \
  -allowProvisioningUpdates CODE_SIGN_STYLE=Automatic CODE_SIGN_IDENTITY="Apple Development" CODE_SIGN_ENTITLEMENTS="$D/swift/SnsSwift-aps.entitlements" build > "$D/build/log-swift-step6-device-aps.txt" 2>&1
echo "exit $?"; grep -E "error:" "$D/build/log-swift-step6-device-aps.txt" | sort -u | head -5
echo "-- ad-hoc（-）で実機向け"
DEVELOPER_DIR=$DEV xcodebuild -project "$D/swift/SnsSwift.xcodeproj" -scheme SnsSwift -configuration Release -destination 'generic/platform=iOS' \
  -derivedDataPath "$D/build/swift-device" -clonedSourcePackagesDirPath "$D/build/swift-spm" -skipPackagePluginValidation -skipMacroValidation \
  CODE_SIGN_STYLE=Manual CODE_SIGN_IDENTITY=- build > "$D/build/log-swift-step6-device-adhoc.txt" 2>&1
echo "exit $?"; grep -E "error:" "$D/build/log-swift-step6-device-adhoc.txt" | sort -u | head -5
echo "-- 署名に使える証明書（security find-identity -v -p codesigning）"
security find-identity -v -p codesigning | tail -3

echo "== (iii) つながっている実機"
DEVELOPER_DIR=$DEV xcrun devicectl list devices 2>&1 | head -10

echo "== 元に戻す（aps-environment なしの Swift・ありの RN を入れ直す）"
swb > "$D/build/log-swift-step6-restore.txt" 2>&1; echo "swift build exit $?"
X install "$SIM" "$SWAPP" && echo "swift install ok"
(cd "$D/rn" && DEVELOPER_DIR=$DEV xcodebuild -workspace ios/snsrn.xcworkspace -scheme snsrn -configuration Release \
  -destination 'generic/platform=iOS Simulator' ARCHS=arm64 ONLY_ACTIVE_ARCH=YES -derivedDataPath ../build/rn5 \
  CODE_SIGN_IDENTITY=- CODE_SIGN_STYLE=Manual build > ../build/log-rn-step6-restore.txt 2>&1); echo "rn build exit $?"
echo "RN の entitlements: $(ents "$RNAPP/snsrn")"
X install "$SIM" "$RNAPP" && echo "rn install ok"

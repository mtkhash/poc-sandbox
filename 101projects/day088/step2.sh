#!/bin/sh
# day88 ステップ2: 2 つのアプリでログインし（SwiftUI → RN）、パスワードの欄が出たか・かかった時間・トークンの置き場所を確かめる
# 前提: SNS を :8100 で動かし、利用者 mobilesim（パスワード quietriverstonebridge）を作ってある。build/ に ad-hoc 署名した .app がある
# 使い方: cd day088 && sh step2.sh > step2.txt 2>&1
set -u
D=$(cd "$(dirname "$0")" && pwd)
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}   # iPhone 17（iOS 27.2）
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
PREF=~/Library/Developer/CoreSimulator/Devices/$SIM/data/Library/Preferences/.GlobalPreferences.plist

echo "== シミュレーターを消して作り直す（Safari の Cookie も消える）"
X shutdown $SIM 2>/dev/null; X erase $SIM; X boot $SIM; X bootstatus $SIM -b >/dev/null; X shutdown $SIM
# Maestro の inputText は、ASWebAuthenticationSession の画面（別のプロセス）に届かないので、キーを押して打つ。かなのキーボードだと押せないので英語に
plutil -replace AppleLanguages -json '["en-US"]' "$PREF"; plutil -replace AppleLocale -string en_US "$PREF"
plutil -replace AppleKeyboards -json '["en_US@sw=QWERTY;hw=Automatic"]' "$PREF"
X boot $SIM; X bootstatus $SIM -b >/dev/null
X install $SIM "$D/build/swift2/Build/Products/Release-iphonesimulator/SnsSwift.app"
X install $SIM "$D/build/rn2/Build/Products/Release-iphonesimulator/snsrn.app"
# 再起動の直後は Maestro の driver が間に合わないことがあるので、空の流れが通るまで流して温める
for i in 1 2 3; do (cd "$D/maestro" && sh ../maestro.sh test -e APP=dev.example.snsswift warmup.yaml >/dev/null 2>&1) && break; done

login() { # 名前 アプリ [Continue を押すか yes/no]
  # Maestro の driver が起動に間に合わない（流れの前に落ちる）時は、3 回まで流し直す
  for i in 1 2 3; do
    out=$(cd "$D/maestro" && sh ../maestro.sh test -e APP=$2 -e CONTINUE=${3:-yes} login.yaml 2>&1)
    d=$(ls -td ~/.maestro/tests/*/ | head -1)
    [ -d "$d/login" ] && break
  done
  pw=$(echo "$out" | grep -q 'Run flow when "^パスワード$" is visible... COMPLETED' && echo 出た || echo 出ない)
  ok=$(echo "$out" | grep -q 'Assert that "ログイン中: mobilesim" is visible... COMPLETED' && echo 名前が出た || echo 失敗)
  # ボタンを押してから名前が出るまで（Maestro の commands.json の各手順の時刻から）
  sec=$(python3 - "$d" <<'PY'
import json,sys,glob
c=json.load(open(glob.glob(sys.argv[1]+'/login/commands.json')[0]))
def t(i): return c[i]['metadata'].get('timestamp')
def find(pred):
    return next(x for x in c if pred(json.dumps(x['command'],ensure_ascii=False)))
s=find(lambda j:'"login"' in j)['metadata']; e=find(lambda j:'ログイン中' in j)['metadata']
print(round((e['timestamp']+e.get('duration',0)-s['timestamp'])/1000,1))
PY
)
  echo "| $1 | $pw | $ok | $sec |"
}

echo "== ログイン（アプリのボタン → 名前が出るまで）"
echo "| 順 | SNS のパスワードの欄 | 結果 | 秒（パスワードが出た時は Maestro がキーを 1 つずつ押す時間を含む） |"
echo "|---|---|---|---|"
login "1. SwiftUI（Safari に Cookie なし）" dev.example.snsswift
login "2. RN（SwiftUI の後）" dev.example.snsrn

sh "$D/step2-storage.sh"

echo "== ephemeral（Safari と Cookie を共有しない）で SwiftUI をログインし直す"
X spawn $SIM defaults write dev.example.snsswift sns.ephemeral -bool YES
(cd "$D/maestro" && sh ../maestro.sh test -e APP=dev.example.snsswift logout.yaml >/dev/null 2>&1)
echo "| 順 | SNS のパスワードの欄 | 結果 | 秒（パスワードが出た時は Maestro がキーを 1 つずつ押す時間を含む） |"
echo "|---|---|---|---|"
login "3. SwiftUI を ephemeral で（1・2 の後）" dev.example.snsswift no
X spawn $SIM defaults delete dev.example.snsswift sns.ephemeral

#!/bin/sh
# day88 ステップ2: ログインの後、シミュレーターのファイル（Mac から見える）に、トークンが平文で残っているか
# 使い方: sh step2-storage.sh（2 つのアプリでログインした後）。トークンの値は出さず、見つかったファイルだけを出す
set -u
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
DATA=~/Library/Developer/CoreSimulator/Devices/$SIM/data
hide() { sed "s#$DATA#<data>#; s#$SIM#<udid>#g; s#/Containers/Data/Application/[0-9A-F-]*#/Containers/Data/Application/<app>#"; }

echo "== アプリのデータの置き場所"
for b in dev.example.snsswift dev.example.snsrn; do echo "$b: $(X get_app_container $SIM $b data | hide)"; done

RN=$(X get_app_container $SIM dev.example.snsrn data)
echo "== RN の AsyncStorage のファイル"
find "$RN/Library" -path '*AsyncLocalStorage*' -type f | hide
AS=$(find "$RN/Library" -path '*AsyncLocalStorage*' -name manifest.json | head -1)
REFRESH=$(python3 -c "import json,sys;print(json.load(open(sys.argv[1])).get('sns.refresh.async',''))" "$AS" 2>/dev/null)
echo "manifest.json のキー: $(python3 -c "import json,sys;print(sorted(json.load(open(sys.argv[1]))))" "$AS")"
echo "refresh（AsyncStorage の値）の長さ: ${#REFRESH}"

[ ${#REFRESH} -ge 40 ] || { echo "refresh が取れないので止める"; exit 1; }
echo "== その refresh の文字列が、シミュレーターの data の下のどこにあるか（grep -r -l）"
grep -r -l -F "$REFRESH" "$DATA" 2>/dev/null | hide
echo "== SNS のアクセストークン（ES256 の JWT で iss=http://localhost:8100）が平文で見つかるファイル"
grep -r -l -F "eyJhbGciOiJFUzI1NiIs" "$DATA" 2>/dev/null | while read -r f; do
  python3 - "$f" <<'PY' | sed "s#$DATA#<data>#; s#/Containers/Data/Application/[0-9A-F-]*#/Containers/Data/Application/<app>#"
import base64,json,re,sys
f=sys.argv[1]; b=open(f,'rb').read()
for m in set(re.findall(rb'eyJhbGciOiJFUzI1NiIs[A-Za-z0-9_-]*\.([A-Za-z0-9_-]+)\.', b)):
    try: p=json.loads(base64.urlsafe_b64decode(m+b'='*(-len(m)%4)))
    except Exception: continue
    if p.get('iss')=='http://localhost:8100': print(f"{f}  (aud={p.get('aud')}, client_id={p.get('client_id')})")
PY
done

echo "== Keychain の DB"
ls -l "$DATA/Library/Keychains/" | sed 1d | awk '{print $5, $9}'
KC="$DATA/Library/Keychains/keychain-2-debug.db"
sqlite3 "$KC" ".tables"
echo "genp（generic password）の列: $(sqlite3 "$KC" "PRAGMA table_info(genp)" | cut -d'|' -f2 | tr '\n' ' ')"
echo "genp の行（agrp・pdmn・data の長さ・data の先頭 8 バイト）:"
sqlite3 "$KC" "SELECT agrp, pdmn, length(data), hex(substr(data,1,8)) FROM genp" | sed 's/^/  /'
echo "service・account は data の中（暗号化）にあり、平文の列にない。agrp（アクセスグループ）と pdmn（いつ読めるか: ck=AfterFirstUnlock, cku=…ThisDeviceOnly）は平文"

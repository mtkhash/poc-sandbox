#!/bin/bash
# day68 ステップ2: CIMD（client_id が文書の URL）。文書は手元のサーバー（127.0.0.1:8199、コンテナからは host.docker.internal:8199）が出す。
#   bash day068/step2-cimd.sh off   … 既定（LAB_OAUTH_CIMD_LOCAL なし）。http・内側のアドレスを断るか
#   bash day068/step2-cimd.sh on    … LAB_OAUTH_CIMD_LOCAL=1 で api を起こし直した後。文書の確かめと、通しの流れ
set -u
GO=http://127.0.0.1:8101
AS=http://localhost:8100
RES=http://127.0.0.1:8104
CB=http://127.0.0.1:33418/callback
D=http://host.docker.internal:8199
j() { curl -s -H 'content-type: application/json' "$@"; }
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
V=$(openssl rand 48 | b64url); C=$(printf %s "$V" | openssl dgst -binary -sha256 | b64url)
A=$(j -XPOST $GO/tokens -d '{"name":"alice","password":"password-day67-alice"}' | jq -r .accessToken)
req() { jq -nc --arg c "$1" --arg r "$CB" --arg ch "$C" --arg res "$RES" '{clientId:$c,redirectUri:$r,responseType:"code",codeChallenge:$ch,codeChallengeMethod:"S256",resource:$res,scope:"read",state:"st-1"}'; }
check() { printf -- '-- %s: ' "$1"; j -w ' [HTTP %{http_code}]' -XPOST $GO/oauth/requests -H "authorization: Bearer $A" -d "$(req "$2")" | jq -c 'if .errors then .errors[0].message else . end' 2>/dev/null || true; echo; }

if [ "${1:-off}" = off ]; then
  check "http の文書" "$D/client.json"
  check "https://localhost" "https://localhost/client.json"
  check "https://127.0.0.1" "https://127.0.0.1:8199/client.json"
  check "https://169.254.169.254（クラウドのメタデータ）" "https://169.254.169.254/latest/meta-data"
  check "パスのない URL" "https://client.example"
  exit
fi

check "正しい文書" "$D/client.json"
check "文書の client_id が URL と違う" "$D/other.json"
check "5KB を超える文書" "$D/big.json"
check "302 で別の URL へ" "$D/redirect.json"
check "ない文書（404）" "$D/none.json"
printf -- '-- 文書にない戻り先: '; j -XPOST $GO/oauth/requests -H "authorization: Bearer $A" -d "$(req "$D/client.json" | jq -c '.redirectUri="http://127.0.0.1:33418/other"')" | jq -c '.errors[0].message'
echo "== CIMD の通しの流れ"
LOC=$(j -XPOST $GO/oauth/grants -H "authorization: Bearer $A" -d "$(req "$D/client.json" | jq -c '. + {approve:true}')" | jq -r .redirect)
echo "$LOC"
CODE=$(python3 -c 'import sys,urllib.parse as u; print(u.parse_qs(u.urlparse(sys.argv[1]).query)["code"][0])' "$LOC")
curl -s -XPOST $AS/oauth/token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$D/client.json" --data-urlencode resource="$RES" |
  jq -c '{token_type, expires_in, scope, refresh: (.refresh_token|length>0), client_id: (.access_token|split(".")[1]|@base64d|fromjson|.client_id)}'

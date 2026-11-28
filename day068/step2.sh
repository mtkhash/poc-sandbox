#!/bin/bash
# day68 ステップ2: SNS の認可サーバーを curl で叩く。同意の画面の代わりに、BFF が呼ぶ Go の口（/oauth/requests・/oauth/grants）を
# alice の JWT で直に呼ぶ（画面を通す形は step2-consent.mjs）。外の窓口（メタデータ・token・register）は edge（:8100）経由。
#   bash day068/step2.sh
set -u
GO=http://127.0.0.1:8101
AS=http://localhost:8100
RES=http://127.0.0.1:8104
CB=http://127.0.0.1:33418/callback
j() { curl -s -H 'content-type: application/json' "$@"; }
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
pkce() { V=$(openssl rand 48 | b64url); C=$(printf %s "$V" | openssl dgst -binary -sha256 | b64url); }
claims() { cut -d. -f"$2" <<<"$1" | tr '_-' '/+' | awk '{l=length($0)%4; if(l==2)$0=$0"=="; else if(l==3)$0=$0"="; print}' | base64 -d 2>/dev/null; echo; }
qget() { python3 -c 'import sys,urllib.parse as u; print(u.parse_qs(u.urlparse(sys.argv[1]).query).get(sys.argv[2],[""])[0])' "$1" "$2"; }
A=$(j -XPOST $GO/tokens -d '{"name":"alice","password":"password-day67-alice"}' | jq -r .accessToken)

echo "== DCR で登録"
REG=$(j -XPOST $AS/oauth/register -d "{\"client_name\":\"day68 の試し\",\"redirect_uris\":[\"$CB\"],\"application_type\":\"native\",\"grant_types\":[\"authorization_code\",\"refresh_token\"],\"token_endpoint_auth_method\":\"none\"}")
echo "$REG"
CID=$(jq -r .client_id <<<"$REG")
echo "-- application_type なし:"; j -XPOST $AS/oauth/register -d "{\"client_name\":\"x\",\"redirect_uris\":[\"$CB\"]}"
echo "-- http の外の戻り先:"; j -XPOST $AS/oauth/register -d '{"client_name":"x","redirect_uris":["http://evil.example/cb"],"application_type":"web"}'

# authorize の頼み（BFF が URL のクエリから作るもの）
req() { jq -nc --arg c "$CID" --arg r "$CB" --arg ch "$C" --arg res "$RES" --arg s "${1:-read}" '{clientId:$c,redirectUri:$r,responseType:"code",codeChallenge:$ch,codeChallengeMethod:"S256",resource:$res,scope:$s,state:"st-123"}'; }
grantcode() { # $1=頼みの JSON → 戻り先から code
  local loc; loc=$(j -XPOST $GO/oauth/grants -H "authorization: Bearer $A" -d "$(jq -c '. + {approve:true}' <<<"$1")" | jq -r .redirect)
  echo "$loc" >&2; qget "$loc" code
}
token() { curl -s -i -XPOST $AS/oauth/token -H 'content-type: application/x-www-form-urlencoded' "$@" | tr -d '\r' | grep -iE '^HTTP/|^cache-control|^\{'; }

echo; echo "== 正常な流れ"
pkce
echo "-- 同意の画面に出すもの:"; j -XPOST $GO/oauth/requests -H "authorization: Bearer $A" -d "$(req)"; echo
CODE=$(grantcode "$(req)")
OUT=$(token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES")
echo "$OUT" | sed -E 's/"(access_token|refresh_token)":"([^"]{12})[^"]*"/"\1":"\2…"/g'
AT=$(echo "$OUT" | grep '^{' | jq -r .access_token); RT=$(echo "$OUT" | grep '^{' | jq -r .refresh_token)
echo "-- header:"; claims "$AT" 1
echo "-- claims:"; claims "$AT" 2

echo; echo "== code を 2 回目"
token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES"
echo "-- その後、1 回目で受け取った refresh:"
token --data-urlencode grant_type=refresh_token --data-urlencode refresh_token="$RT" --data-urlencode client_id="$CID"

echo; echo "== verifier 違い"
pkce; CODE=$(grantcode "$(req)" 2>/dev/null)
token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$(openssl rand 48 | b64url)" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES"
echo "-- 同じ code を正しい verifier で（verifier 違いでも 1 回使った扱い）:"
token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES"

echo; echo "== token の resource が authorize と違う"
pkce; CODE=$(grantcode "$(req)" 2>/dev/null)
token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="http://127.0.0.1:9999"

echo; echo "== refresh を回す → 使い済みをもう一度 → 系列の新しい方"
pkce; CODE=$(grantcode "$(req)" 2>/dev/null)
R1=$(curl -s -XPOST $AS/oauth/token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES" | jq -r .refresh_token)
OUT=$(token --data-urlencode grant_type=refresh_token --data-urlencode refresh_token="$R1" --data-urlencode client_id="$CID")
echo "$OUT" | sed -E 's/"(access_token|refresh_token)":"([^"]{12})[^"]*"/"\1":"\2…"/g'
R2=$(echo "$OUT" | grep '^{' | jq -r .refresh_token)
echo "-- R1 をもう一度:"; token --data-urlencode grant_type=refresh_token --data-urlencode refresh_token="$R1" --data-urlencode client_id="$CID"
echo "-- R2（系列の新しい方）:"; token --data-urlencode grant_type=refresh_token --data-urlencode refresh_token="$R2" --data-urlencode client_id="$CID"
echo "-- refresh で scope を広げる（read → read write）:"
pkce; CODE=$(grantcode "$(req)" 2>/dev/null)
R3=$(curl -s -XPOST $AS/oauth/token --data-urlencode grant_type=authorization_code --data-urlencode code="$CODE" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES" | jq -r .refresh_token)
token --data-urlencode grant_type=refresh_token --data-urlencode refresh_token="$R3" --data-urlencode client_id="$CID" --data-urlencode scope="read write"

echo; echo "== authorize の頼みがおかしい（/oauth/requests の応答）"
pkce
for case in \
  'redirect_uri 違い|.redirectUri="https://evil.example/callback"' \
  'redirect_uri のポート違い（127.0.0.1）|.redirectUri="http://127.0.0.1:5555/callback"' \
  '知らない client_id|.clientId="dcr_unknown"' \
  'resource 違い|.resource="http://127.0.0.1:9999"' \
  'resource なし|del(.resource)' \
  'scope 不正|.scope="admin"' \
  'PKCE なし|del(.codeChallenge)' \
  'method=plain|.codeChallengeMethod="plain"'; do
  name=${case%%|*}; f=${case#*|}
  printf -- '-- %s: ' "$name"
  j -s -w ' [HTTP %{http_code}]' -XPOST $GO/oauth/requests -H "authorization: Bearer $A" -d "$(req | jq -c "$f")"; echo
done
echo "-- grants に redirect_uri 違いで approve:"
j -w ' [HTTP %{http_code}]' -XPOST $GO/oauth/grants -H "authorization: Bearer $A" -d "$(req | jq -c '.redirectUri="https://evil.example/callback" | . + {approve:true}')"; echo
echo "-- 拒否（approve:false）:"
j -XPOST $GO/oauth/grants -H "authorization: Bearer $A" -d "$(req | jq -c '. + {approve:false}')"; echo
echo "-- JWT なし:"; j -w ' [HTTP %{http_code}]' -XPOST $GO/oauth/requests -d "$(req)"; echo
echo "-- edge から Go の内側の口（/oauth/requests）へ:"; curl -s -o /dev/null -w '%{http_code} %{content_type}\n' -XPOST $AS/oauth/requests -H 'content-type: application/json' -d "$(req)"

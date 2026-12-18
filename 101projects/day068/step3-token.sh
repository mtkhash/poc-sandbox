#!/bin/bash
# day68 ステップ3: alice が同意した aud=MCP のトークンを 1 つ出す（計測用）。$1=scope（既定 read）
set -u
GO=http://127.0.0.1:8101; AS=http://localhost:8100; RES=http://127.0.0.1:8104; CB=http://127.0.0.1:33418/callback
j() { curl -s -H 'content-type: application/json' "$@"; }
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
V=$(openssl rand 48 | b64url); C=$(printf %s "$V" | openssl dgst -binary -sha256 | b64url)
A=$(j -XPOST $GO/tokens -d '{"name":"alice","password":"password-day67-alice"}' | jq -r .accessToken)
CID=$(j -XPOST $AS/oauth/register -d "{\"client_name\":\"day68 計測\",\"redirect_uris\":[\"$CB\"],\"application_type\":\"native\"}" | jq -r .client_id)
r=$(jq -nc --arg c "$CID" --arg r "$CB" --arg ch "$C" --arg res "$RES" --arg s "${1:-read}" '{clientId:$c,redirectUri:$r,responseType:"code",codeChallenge:$ch,codeChallengeMethod:"S256",resource:$res,scope:$s,state:"s",approve:true}')
code=$(j -XPOST $GO/oauth/grants -H "authorization: Bearer $A" -d "$r" | jq -r .redirect | python3 -c 'import sys,urllib.parse as u; print(u.parse_qs(u.urlparse(sys.stdin.read().strip()).query)["code"][0])')
curl -s -XPOST $AS/oauth/token --data-urlencode grant_type=authorization_code --data-urlencode code="$code" --data-urlencode code_verifier="$V" \
  --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES" | jq -r .access_token

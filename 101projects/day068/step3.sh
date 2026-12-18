#!/bin/bash
# day68 ステップ3: MCP サーバー（OAuth のリソースサーバー）と、トークンの交換（RFC 8693）を curl で叩く。
# 先に: SNS_MCP_CLIENT_SECRET=… go run ./products/sns/mcp -http 127.0.0.1:8104 -write
#   bash day068/step3.sh
set -u
GO=http://127.0.0.1:8101
AS=http://localhost:8100
RES=http://127.0.0.1:8104
MCP=$RES/
V2=http://localhost:8101/v2
CB=http://127.0.0.1:33418/callback
SECRET=${SNS_MCP_CLIENT_SECRET:?}
here=$(cd "$(dirname "$0")" && pwd)
j() { curl -s -H 'content-type: application/json' "$@"; }
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
pkce() { V=$(openssl rand 48 | b64url); C=$(printf %s "$V" | openssl dgst -binary -sha256 | b64url); }
claims() { cut -d. -f2 <<<"$1" | tr '_-' '/+' | awk '{l=length($0)%4; if(l==2)$0=$0"=="; else if(l==3)$0=$0"="; print}' | base64 -d 2>/dev/null; echo; }
qget() { python3 -c 'import sys,urllib.parse as u; print(u.parse_qs(u.urlparse(sys.argv[1]).query).get(sys.argv[2],[""])[0])' "$1" "$2"; }
A=$(j -XPOST $GO/tokens -d '{"name":"alice","password":"password-day67-alice"}' | jq -r .accessToken)
CID=$(j -XPOST $AS/oauth/register -d "{\"client_name\":\"day68 ステップ3\",\"redirect_uris\":[\"$CB\"],\"application_type\":\"native\"}" | jq -r .client_id)
# 同意（alice が許可）→ code → aud=MCP のトークン。$1=scope
mcptoken() {
  pkce
  local r loc code
  r=$(jq -nc --arg c "$CID" --arg r "$CB" --arg ch "$C" --arg res "$RES" --arg s "$1" '{clientId:$c,redirectUri:$r,responseType:"code",codeChallenge:$ch,codeChallengeMethod:"S256",resource:$res,scope:$s,state:"s",approve:true}')
  loc=$(j -XPOST $GO/oauth/grants -H "authorization: Bearer $A" -d "$r" | jq -r .redirect)
  code=$(qget "$loc" code)
  curl -s -XPOST $AS/oauth/token --data-urlencode grant_type=authorization_code --data-urlencode code="$code" --data-urlencode code_verifier="$V" \
    --data-urlencode redirect_uri="$CB" --data-urlencode client_id="$CID" --data-urlencode resource="$RES" | jq -r .access_token
}
M='"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"curl","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}'
# $1=トークン $2=method $3=name（tools/call の時）$4=引数
rpc() {
  local params args='{}'
  [ $# -ge 4 ] && args=$4
  if [ "$2" = tools/call ]; then params='{"name":"'"$3"'","arguments":'"$args"','"$M"'}'; else params='{'"$M"'}'; fi
  curl -si -XPOST "$MCP" ${1:+-H "Authorization: Bearer $1"} -H 'content-type: application/json' -H 'accept: application/json, text/event-stream' \
    -H 'MCP-Protocol-Version: 2026-07-28' -H "Mcp-Method: $2" ${3:+-H "Mcp-Name: $3"} \
    -d '{"jsonrpc":"2.0","id":1,"method":"'"$2"'","params":'"$params"'}' | tr -d '\r'
}
show() { awk 'NR==1{print "  " $2} tolower($0)~/^www-authenticate/{print "  " $0} /^data: /{print "  " substr($0,1,220)} /^[a-z{]/ && !/^data:/ && !/:/{print "  " $0}' ; }
xchg() { curl -s -i -XPOST $AS/oauth/token -H 'content-type: application/x-www-form-urlencoded' "$@" | tr -d '\r' | grep -E '^HTTP/|^\{|^WWW' ; }

READ=$(mcptoken read); RW=$(mcptoken "read write")
echo "== MCP 宛てのトークンの claims"; claims "$READ"

echo; echo "== PRM"; curl -s $RES/.well-known/oauth-protected-resource; echo
echo "-- パス付き:"; curl -s -o /dev/null -w '%{http_code}\n' $RES/.well-known/oauth-protected-resource/mcp

echo; echo "== MCP の入口"
echo "-- トークンなし:";       rpc "" tools/list | show
echo "-- 署名を壊す:";         rpc "${READ%?????}AAAAA" tools/list | show
SUB=$(claims "$READ" | jq -r .sub); NOW=$(date +%s)
# 署名の鍵は compose の既定値を読む（ファイルに書かない）
export OAUTH_SIGNING_KEY="${OAUTH_SIGNING_KEY:-$(docker compose -f "$here/../products/sns/compose.yaml" config --format json | jq -r .services.api.environment.OAUTH_SIGNING_KEY)}"
EXP=$(python3 "$here/step3-sign.py" "{\"iss\":\"$AS\",\"sub\":\"$SUB\",\"aud\":[\"$RES\"],\"scope\":\"read\",\"client_id\":\"$CID\",\"iat\":$((NOW-700)),\"exp\":$((NOW-100)),\"jti\":\"expired-1\"}")
echo "-- 期限切れ（100 秒前）:"; rpc "$EXP" tools/list | show
X=$(curl -s -XPOST $AS/oauth/token -u "sns-mcp:$SECRET" --data-urlencode grant_type=urn:ietf:params:oauth:grant-type:token-exchange \
  --data-urlencode subject_token="$READ" --data-urlencode subject_token_type=urn:ietf:params:oauth:token-type:access_token --data-urlencode resource="$V2" | jq -r .access_token)
echo "-- aud=/v2（交換したもの）を MCP へ:"; rpc "$X" tools/list | show
echo "-- 正しいトークンで tools/list:"; rpc "$READ" tools/list | grep -o '"name":"[a-z_]*"' | tr '\n' ' '; echo
echo "-- 正しいトークンで get_me:"; rpc "$READ" tools/call get_me | show

echo; echo "== aud=MCP のトークンをそのまま /v2 へ（passthrough）"
curl -s -i $GO/v2/me -H "authorization: Bearer $READ" | tr -d '\r' | grep -E '^HTTP/|^WWW|^\{'
echo "-- 交換したもの（aud=/v2）で /v2 へ:"
curl -s -i $GO/v2/me -H "authorization: Bearer $X" | tr -d '\r' | grep -E '^HTTP/|^\{' | cut -c1-160
echo "-- 交換したもので /v1 へ（凍結。受けない）:"
curl -s -i $GO/v1/me -H "authorization: Bearer $X" | tr -d '\r' | grep -E '^HTTP/|^\{' | cut -c1-200
echo "-- 交換したもので内部の口（BFF の JWT の入口）へ:"
curl -s -i $GO/me -H "authorization: Bearer $X" | tr -d '\r' | grep -E '^HTTP/|^\{' | cut -c1-200

echo; echo "== 交換"
ex=(--data-urlencode grant_type=urn:ietf:params:oauth:grant-type:token-exchange --data-urlencode subject_token_type=urn:ietf:params:oauth:token-type:access_token)
echo "-- 正しい（read）:"; OUT=$(curl -s -XPOST $AS/oauth/token -u "sns-mcp:$SECRET" "${ex[@]}" --data-urlencode subject_token="$READ" --data-urlencode resource="$V2")
echo "$OUT" | sed -E 's/"access_token":"([^"]{12})[^"]*"/"access_token":"\1…"/'
echo "   claims:"; claims "$(jq -r .access_token <<<"$OUT")"
echo "-- 秘密なし（client_id=sns-mcp を本文に）:"; xchg "${ex[@]}" --data-urlencode client_id=sns-mcp --data-urlencode subject_token="$READ" --data-urlencode resource="$V2"
echo "-- 秘密が違う:"; xchg -u "sns-mcp:wrong-secret-wrong-secret-wrong-secret" "${ex[@]}" --data-urlencode subject_token="$READ" --data-urlencode resource="$V2"
echo "-- 公開クライアント（DCR の ${CID}）:"; xchg "${ex[@]}" --data-urlencode client_id="$CID" --data-urlencode subject_token="$READ" --data-urlencode resource="$V2"
echo "-- scope を広げる（read → read write）:"; xchg -u "sns-mcp:$SECRET" "${ex[@]}" --data-urlencode subject_token="$READ" --data-urlencode resource="$V2" --data-urlencode scope="read write"
echo "-- 交換したもの（aud=/v2）をもう一度交換:"; xchg -u "sns-mcp:$SECRET" "${ex[@]}" --data-urlencode subject_token="$X" --data-urlencode resource="$V2"
echo "-- 宛先を /v2 以外に:"; xchg -u "sns-mcp:$SECRET" "${ex[@]}" --data-urlencode subject_token="$READ" --data-urlencode resource="http://evil.example"
echo "-- 期限切れの subject:"; xchg -u "sns-mcp:$SECRET" "${ex[@]}" --data-urlencode subject_token="$EXP" --data-urlencode resource="$V2"

echo; echo "== 道具ごとの範囲（-write）"
echo "-- read のトークンで create_post:"; rpc "$READ" tools/call create_post '{"body":"day68 step3 read"}' | show
echo "-- read write のトークンで create_post:"; rpc "$RW" tools/call create_post '{"body":"day68 step3 で投稿（後で消す）"}' | show

echo "READ=$READ" > "$here/out/step3-tokens.env"

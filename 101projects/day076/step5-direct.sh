#!/bin/bash
# day76 ステップ5 B: ホストから Go に直に、有効な利用者の JWT を付けて内部の API（GET /me）を呼ぶ。
# 使い方: day076/step5-direct.sh <none|token|mtls>（compose の BFF_AUTH と合わせる）
# （macOS の bash 3.2 は空の配列を set -u で未定義と見るので付けない）
mode=$1
d=$(cd "$(dirname "$0")" && pwd)
C=$d/certs
GO=http://127.0.0.1:8101
TLS=https://127.0.0.1:8443
KEY=${SERVICE_TOKEN_KEY:-local-only-service-token-key-sns}

# svc <iat のずれ秒> <寿命秒> <aud>: BFF と同じ形のサービス用のトークン
svc() {
  node -e '
    const c = require("node:crypto"); const [off, life, aud, key] = process.argv.slice(1);
    const b = (o) => Buffer.from(JSON.stringify(o)).toString("base64url");
    const iat = Math.floor(Date.now() / 1000) + Number(off);
    const s = b({ alg: "HS256", typ: "JWT" }) + "." + b({ sub: "sns-web", aud, iat, exp: iat + Number(life) });
    process.stdout.write(s + "." + c.createHmac("sha256", key).update(s).digest("base64url"));' -- "$1" "$2" "$3" "$KEY"
}

# 利用者を作ってトークンを取る（BFF と同じ証明を付けて。証明が要らない none は直に）
name="d76direct$(date +%s)"
pw="${name}-password-day76-xyz"
body_u="{\"name\":\"$name\",\"displayName\":\"$name\",\"password\":\"$pw\"}"
body_t="{\"name\":\"$name\",\"password\":\"$pw\"}"
case $mode in
  none)  auth=(); base=$GO ;;
  token) auth=(-H "X-Service-Token: $(svc 0 60 sns-api)"); base=$GO ;;
  mtls)  auth=(--cacert "$C/ca.crt" --cert "$C/client.crt" --key "$C/client.key"); base=$TLS ;;
esac
curl -s -o /dev/null "${auth[@]}" -H 'Content-Type: application/json' -d "$body_u" "$base/users"
jwt=$(curl -s "${auth[@]}" -H 'Content-Type: application/json' -d "$body_t" "$base/tokens" | jq -r .accessToken)
[ -n "$jwt" ] && [ "$jwt" != null ] || { echo "利用者の JWT が取れない"; exit 1; }
U=(-H "Authorization: Bearer $jwt")

row() { # 説明 curl の引数…
  local what=$1; shift
  local out code err
  out=$(curl -sS -o /dev/null -w '%{http_code}' "$@" 2>/tmp/d76-curl.err); err=$(tr '\n' ' ' </tmp/d76-curl.err | cut -c1-200)
  printf '| %s | %s | %s | %s |\n' "$mode" "$what" "$out" "$err"
}

echo "| モード | 呼び方 | 状態 | curl のエラー |"
echo "|---|---|---|---|"
row "8101 平文・利用者の JWT だけ" "${U[@]}" "$GO/me"
if [ "$mode" = token ]; then
  row "8101・サービス用のトークン 期限切れ（2分前に作った60秒）" "${U[@]}" -H "X-Service-Token: $(svc -120 60 sns-api)" "$GO/me"
  row "8101・サービス用のトークン aud 違い" "${U[@]}" -H "X-Service-Token: $(svc 0 60 other)" "$GO/me"
  row "8101・サービス用のトークン 寿命1時間" "${U[@]}" -H "X-Service-Token: $(svc 0 3600 sns-api)" "$GO/me"
  row "8101・サービス用のトークン 正しい" "${U[@]}" -H "X-Service-Token: $(svc 0 60 sns-api)" "$GO/me"
fi
if [ "$mode" = mtls ]; then
  row "8443・証明書なし" "${U[@]}" --cacert "$C/ca.crt" "$TLS/me"
  row "8443・別の CA の証明書（CN=sns-web）" "${U[@]}" --cacert "$C/ca.crt" --cert "$C/fake-client.crt" --key "$C/fake-client.key" "$TLS/me"
  row "8443・同じ CA の別の名前（CN=lb）" "${U[@]}" --cacert "$C/ca.crt" --cert "$C/lb-client.crt" --key "$C/lb-client.key" "$TLS/me"
  row "8443・正しい証明書" "${U[@]}" --cacert "$C/ca.crt" --cert "$C/client.crt" --key "$C/client.key" "$TLS/me"
fi
# 守りの外の道（どのモードでも同じに答えるか）
row "8101 /readyz" "$GO/readyz"
row "8101 /v2/users/{name}（API キーなし）" "$GO/v2/users/$name"
row "8101 /.well-known/oauth-authorization-server" "$GO/.well-known/oauth-authorization-server"
row "8101 POST /backchannel-logout（中身なし）" -X POST -H 'Content-Type: application/x-www-form-urlencoded' -d 'logout_token=x' "$GO/backchannel-logout"

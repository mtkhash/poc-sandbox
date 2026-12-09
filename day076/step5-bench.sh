#!/bin/bash
# day76 ステップ5 D: 3つのモードで Go を立て直し、compose のネットワークの中から step5-bench を流す。
# 使い方: day076/step5-bench.sh <bench のバイナリ（linux/arm64）>
bin=$1
d=$(cd "$(dirname "$0")" && pwd)
cd "$d/../products/sns" || exit 1
KEY=local-only-service-token-key-sns
run() { docker run --rm --network sns_default -v "$bin":/bench:ro -v "$d/certs":/certs:ro -e SERVICE_TOKEN_KEY=$KEY alpine:3.23 /bench "$@"; }
jwt_for() { # 利用者を作って JWT を取る（コンテナの中から、モードに合った証明を付けて）
  local mode=$1 name="d76bench$(date +%s)"
  local pw="${name}-password-day76-xyz"
  local args=() H=http://127.0.0.1:8101
  case $mode in
    token) args=(-H "X-Service-Token: $(KEY=$KEY node -e 'const c=require("node:crypto");const b=o=>Buffer.from(JSON.stringify(o)).toString("base64url");const i=Math.floor(Date.now()/1000);const s=b({alg:"HS256",typ:"JWT"})+"."+b({sub:"sns-web",aud:"sns-api",iat:i,exp:i+60});process.stdout.write(s+"."+c.createHmac("sha256",process.env.KEY).update(s).digest("base64url"))')") ;;
    mtls) args=(--cacert "$d/certs/ca.crt" --cert "$d/certs/client.crt" --key "$d/certs/client.key"); H=https://127.0.0.1:8443 ;;
  esac
  curl -s -o /dev/null "${args[@]}" -H 'Content-Type: application/json' -d "{\"name\":\"$name\",\"displayName\":\"$name\",\"password\":\"$pw\"}" "$H/users"
  curl -s "${args[@]}" -H 'Content-Type: application/json' -d "{\"name\":\"$name\",\"password\":\"$pw\"}" "${H}/tokens" | jq -r .accessToken
}
echo "| モード | URL | 回数 | 平均 ms | p50 | p95 | p99 | 状態 |"
echo "|---|---|---|---|---|---|---|---|"
for m in none token mtls; do
  b=$m; [ $m = none ] && b=
  BFF_AUTH=$b docker compose up -d api >/dev/null 2>&1
  for i in $(seq 1 30); do curl -s -o /dev/null http://127.0.0.1:8101/readyz && break; sleep 0.5; done
  sleep 1
  jwt=$(jwt_for $m)
  [ -n "$jwt" ] && [ "$jwt" != null ] || { echo "JWT が取れない: $m"; exit 1; }
  case $m in
    none)  run -mode none -url http://api:8080/__bench; run -mode none -url http://api:8080/me -jwt "$jwt" ;;
    token) run -mode token -url http://api:8080/__bench; run -mode token -url http://api:8080/me -jwt "$jwt" ;;
    mtls)  for x in mtls mtls-new; do run -mode $x -url https://api:8443/__bench; run -mode $x -url https://api:8443/me -jwt "$jwt"; done ;;
  esac
done

#!/usr/bin/env bash
# day75 ステップ4: 動いている API に、使い捨ての人と API キーを作り、day27 の「SNS 使い始め」を Postman CLI で流す。
# CI でも手元でも同じ。API キーはファイルに置かず --env-var で渡す
#   API=http://127.0.0.1:8101 day075/postman-run.sh
set -euo pipefail
cd "$(dirname "$0")/.."
API=${API:-http://127.0.0.1:8101}
j() { curl -sS -H 'content-type: application/json' "$@"; }

# API が受け付けるまで待つ（起動の時間に入れる）
for _ in $(seq 1 60); do curl -s -o /dev/null "$API/v2/openapi.yaml" && break; sleep 0.5; done

# 毎回べつの人（DB を作り直さなくても流せる）
u="ci$(date +%s)$RANDOM"
j -XPOST "$API/users" -d "{\"name\":\"$u\",\"password\":\"password-$u\",\"displayName\":\"$u\"}" >/dev/null
tok=$(j -XPOST "$API/tokens" -d "{\"name\":\"$u\",\"password\":\"password-$u\"}" | jq -r .accessToken)
key=$(j -XPOST "$API/me/api-keys" -H "authorization: Bearer $tok" -d '{"name":"ci","scopes":["read","write"]}' | jq -r .key)

postman collection run "day027/external/postman/collections/SNS 使い始め" \
  -e day027/external/postman/environments/local.yaml \
  --env-var "origin=$API" --env-var "apiKey=$key" --env-var "myName=$u"

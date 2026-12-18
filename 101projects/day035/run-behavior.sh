#!/bin/sh
# behavior.mjs を流す。api を偽の相手（BFF の知らせ・Google・Claude）に向けて起動し直してから流す。
# 使い方: day035/run-behavior.sh [出力ファイル]   （終わったら通常の api に戻す）
cd "$(dirname "$0")/../products/sns" || exit 1
H=http://host.docker.internal
PWNED_PASSWORDS_URL=off LOGIN_IP_BURST=1000 BFF_REVALIDATE_URL=$H:8197/api/revalidate \
  GOOGLE_CLIENT_ID=test-client OIDC_ISSUER=$H:8198 ANTHROPIC_API_KEY=dummy AI_BASE_URL=$H:8199 AI_MAX_RETRIES=0 \
  docker compose up -d --force-recreate api >/dev/null 2>&1
sleep 4
node ../../day035/behavior.mjs > "${1:-/dev/stdout}" 2>&1
PWNED_PASSWORDS_URL=off docker compose up -d --force-recreate api >/dev/null 2>&1

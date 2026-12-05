#!/bin/sh
# ステップ5: 店を起動する（公開の送り先の秘密 STRIPE_ENDPOINT_SECRET で確かめる。logs/fail があれば 500）
cd "$(dirname "$0")"
set -a; . ./.env; set +a
export STRIPE_WEBHOOK_SECRET="$(stripe listen --print-secret 2>/dev/null)"
cd shop && LAB_FAIL=1 exec /tmp/day72shop

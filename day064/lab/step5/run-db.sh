#!/bin/sh
# day64 ステップ5 の 2: SNS の api と db の間に中継（dbdelay64）を挟み、往復 0・1・50ms で GET を測る。TOKEN_GEN_TTL 0 と 5s。
# 比べとして中継なし（direct）も。api が db に向ける URL（account・social・keys・ledger）だけを中継に替える。DATABASE_URL（app）は起動の時だけ
cd "$(dirname "$0")"
SNS=../../../products/sns
login() {
  curl -s -X POST http://127.0.0.1:8101/tokens -H 'Content-Type: application/json' \
    -d '{"name":"spof64a","password":"spof-password-day64-river"}' | sed -E 's/.*"accessToken":"([^"]+)".*/\1/'
}
for ttl in 0 5s; do
  for d in direct 0ms 1ms 50ms; do
    if [ $d = direct ]; then h=db; docker rm -f dbdelay64 >/dev/null 2>&1; else h=dbdelay64; sh delay.sh dbdelay64 sns_default db:5432 $d; fi
    (cd $SNS && TOKEN_GEN_TTL=$ttl \
      DATABASE_URL_ACCOUNT=postgres://sns_account:sns_account@$h:5432/sns \
      DATABASE_URL_SOCIAL=postgres://sns_social:sns_social@$h:5432/sns \
      DATABASE_URL_KEYS=postgres://sns_keys:sns_keys@$h:5432/keys \
      DATABASE_URL_LEDGER=postgres://sns_ledger:sns_ledger@$h:5432/ledger \
      docker compose up -d --no-deps --wait api >/dev/null 2>&1)
    sleep 1
    tok=$(login)
    for r in 1 2; do
      go run ./http -token "$tok" -label "ttl=$ttl $d #$r" /timeline /users/spof64a/posts
    done
  done
done
docker rm -f dbdelay64 >/dev/null 2>&1
(cd $SNS && docker compose up -d --no-deps --wait api >/dev/null 2>&1)

#!/usr/bin/env bash
# day60 ステップ2: DELETE /me で退会し、受け付けの直後の入口と、消す係の後の残りを数える
#   TAG=c bash step2.sh            # A: 失敗なし
#   TAG=d bash step2.sh fail       # B: LAB_ERASE_FAIL=storage の api で（初回はストレージの所で失敗、ERASE_EVERY の後にやり直す）
# 先に TAG=… node setup1.mjs > out2/setup$TAG.json
set -u
cd "$(dirname "$0")"
TAG=${TAG:?} MODE=${1:-ok}
S=out2/setup$TAG.json
NAME=quit60$TAG
PW=quit-password-day60-xyz
j() { python3 -c "import json;d=json.load(open('$S'));print($1)"; }
ACCESS=$(j 'd["access"]') REFRESH=$(j 'd["refresh"]') KEY=$(j 'd["apiKey"]') COOKIE=$(j 'd["cookie"]') MEDIA=$(j 'd["media"][0]["url"]') UPLOAD=$(j 'd["uploadId"]')
DC="docker compose -f ../../products/sns/compose.yaml"
sql() { $DC exec -T db psql -U app -d sns -At -c "$1"; }
UID_=$(sql "SELECT id FROM users WHERE name = '$NAME'")
echo "$UID_" > out2/uid$TAG
count() { UPLOAD_ID=$UPLOAD bash count.sh "$NAME" "$UID_" > "out2/$1$TAG.txt" 2>&1; }
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
# 本文は先に変数に入れる（macOS の bash 3.2 は "$(... -d "{\"…\"}" …)" の入れ子の引用符を読み違え、400 を2回出した）
LOGIN_BODY=$(printf '{"name":"%s","password":"%s"}' "$NAME" "$PW")
DELETE_BODY=$(printf '{"password":"%s"}' "$PW")
REFRESH_BODY=$(printf '{"refreshToken":"%s"}' "$REFRESH")
REGISTER_BODY=$(printf '{"name":"%s","password":"%s-new","displayName":"別の人"}' "$NAME" "$PW")

doors() {
  printf 'JWT     GET /me                 %s\n' "$(code -H "Authorization: Bearer $ACCESS" http://127.0.0.1:8101/me)"
  printf 'APIキー GET /v2/me              %s\n' "$(code -H "Authorization: Bearer $KEY" http://127.0.0.1:8101/v2/me)"
  printf 'ログイン POST /tokens           %s\n' "$(code -H 'Content-Type: application/json' -d "$LOGIN_BODY" http://127.0.0.1:8101/tokens)"
  printf '画像    署名付きの URL          %s\n' "$(code "$MEDIA")"
  local out; out=$(curl -s -o out2/page$TAG.html -w '%{http_code}' -H "Cookie: $COOKIE" http://localhost:8100/settings)
  printf '画面    GET /settings           %s 名前の出現=%s\n' "$out" "$(grep -o "$NAME" out2/page$TAG.html | wc -l | tr -d ' ')"
}

count before
echo "== 退会（DELETE /me）"
T0=$(python3 -c 'import time;print(time.time())')
printf 'DELETE /me %s\n' "$(curl -s -o /dev/null -w '%{http_code} %{time_total}s' -X DELETE -H "Authorization: Bearer $ACCESS" -H 'Content-Type: application/json' -d "$DELETE_BODY" http://127.0.0.1:8101/me)"
echo "== 受け付けの直後"; doors
printf 'refresh POST /tokens/refresh   %s\n' "$(code -H 'Content-Type: application/json' -d "$REFRESH_BODY" http://127.0.0.1:8101/tokens/refresh)"

wait_state() { # erasures の行が条件を満たすまで待つ（最大 40 秒）
  for _ in $(seq 1 200); do [ "$(sql "SELECT count(*) FROM erasures WHERE user_id = '$UID_' AND $1")" = 1 ] && return 0; sleep 0.2; done; return 1
}
row() { sql "SELECT state, attempts, coalesce(last_error, '-'), round(extract(epoch FROM (coalesce(done_at, now()) - created_at)) * 1000) || 'ms' FROM erasures WHERE user_id = '$UID_'"; }

if [ "$MODE" = fail ]; then
  wait_state "attempts >= 1"; sleep 2   # Tempo の取り込みを待つ
  echo "== 1回目の後 erasures: $(row)"; count after1
  wait_state "state = 'done'"; sleep 2
  echo "== 2回目の後 erasures: $(row)"; count after2
else
  wait_state "state = 'done'"; sleep 2
  echo "== 消した後 erasures: $(row)"; count after
fi
T1=$(python3 -c 'import time;print(time.time())')
python3 -c "print('受け付けから済むまで（この道具で見た）: %.0f ms' % (($T1 - $T0) * 1000))"
echo "== 消した後の入口"; doors
echo "== 名前の再利用"
printf 'POST /users %s\n' "$(code -H 'Content-Type: application/json' -d "$REGISTER_BODY" http://127.0.0.1:8101/users)"
printf '友だち宛ての知らせに古い名前: %s\n' "$(sql "SELECT count(*) FROM notifications WHERE data->>'by' = '$NAME'")"

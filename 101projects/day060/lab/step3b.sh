#!/usr/bin/env bash
# day60 ステップ3 B: 暗号シュレッディング。quit60g を作る → sns を dump → DELETE /me で消し終える（鍵も消える）
# → dump を別の DB（sns_restore）に戻し、今の keys の鍵で開けるかを数える（../../products/sns/api の cmd/datakey audit）
#   TAG=g bash step3b.sh   （先に TAG=g node setup1.mjs > out3/setupg.json）
set -u
cd "$(dirname "$0")"
TAG=${TAG:?}
NAME=quit60$TAG PW=quit-password-day60-xyz
DC="docker compose -f ../../products/sns/compose.yaml"
sql() { $DC exec -T db psql -U app -d "${2:-sns}" -At -c "$1"; }
LOGIN=$(printf '{"name":"%s","password":"%s"}' "$NAME" "$PW")
UID_=$(sql "SELECT id FROM users WHERE name = '$NAME'")
echo "$UID_" > out3/uid$TAG
audit() { (cd ../../products/sns/api && go run ./cmd/datakey audit -sns "postgres://app:app@127.0.0.1:5436/$1" -user "$NAME") | sort; }

echo "== 1. dump（$NAME がいる時）と、その時点の鍵で開けるか"
$DC exec -T db pg_dump -U app sns > out3/backup$TAG.sql
echo "keys の行: $(sql "SELECT count(*) FROM user_keys WHERE user_id = '$UID_'" keys)"
printf 'dump の中の平文: 名前 %s 行・本文 %s 行・表示名 %s 行\n' "$(grep -c "$NAME" out3/backup$TAG.sql)" "$(grep -c "$NAME の" out3/backup$TAG.sql)" "$(grep -c '退会する人' out3/backup$TAG.sql)"

echo "-- 消す前の sns を、今の鍵で"
audit sns | tee out3/audit-before$TAG.txt

echo "== 2. DELETE /me"
TOKEN=$(curl -s -H 'Content-Type: application/json' -d "$LOGIN" http://127.0.0.1:8101/tokens | python3 -c 'import json,sys;print(json.load(sys.stdin)["accessToken"])')
BODY=$(printf '{"password":"%s"}' "$PW")
curl -s -o /dev/null -w 'DELETE /me %{http_code}\n' -X DELETE -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$BODY" http://127.0.0.1:8101/me
for i in $(seq 1 100); do [ "$(sql "SELECT state FROM erasures WHERE user_id = '$UID_'")" = done ] && break; sleep 0.2; done
echo "erasures: $(sql "SELECT state, attempts FROM erasures WHERE user_id = '$UID_'")"
echo "keys の行: $(sql "SELECT count(*) FROM user_keys WHERE user_id = '$UID_'" keys)"

echo "== 3. dump を sns_restore に戻して、今の鍵で開ける"
sql "DROP DATABASE IF EXISTS sns_restore WITH (FORCE)" postgres
sql "CREATE DATABASE sns_restore OWNER app" postgres
$DC exec -T db psql -q -U app -d sns_restore < out3/backup$TAG.sql > out3/restore-b$TAG.log 2>&1
audit sns_restore | tee out3/audit$TAG.txt

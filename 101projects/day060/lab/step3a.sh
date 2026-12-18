#!/usr/bin/env bash
# day60 ステップ3 A: 戻したら消し直す。quit60f を作る → sns を dump → DELETE /me で消し終える（台帳に入る）→ 友だちが投稿する（失われる書き込み）
# → sns を捨てて dump から作り直す → すぐログインを試す → 係が消し直すまでの秒数 → count.sh
#   TAG=f bash step3a.sh   （先に TAG=f node setup1.mjs > out3/setupf.json）
set -u
cd "$(dirname "$0")"
TAG=${TAG:?}
NAME=quit60$TAG FRIEND=friend60$TAG PW=quit-password-day60-xyz
S=out3/setup$TAG.json
j() { python3 -c "import json;d=json.load(open('$S'));print($1)"; }
UPLOAD=$(j 'd["uploadId"]')
DC="docker compose -f ../../products/sns/compose.yaml"
sql() { $DC exec -T db psql -U app -d "${2:-sns}" -At -c "$1"; }
now() { python3 -c 'import time;print(time.time())'; }
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
LOGIN=$(printf '{"name":"%s","password":"%s"}' "$NAME" "$PW")
UID_=$(sql "SELECT id FROM users WHERE name = '$NAME'")
echo "$UID_" > out3/uid$TAG

echo "== 1. 戻す元の dump（$NAME がいる時）"
$DC exec -T db pg_dump -U app sns > out3/backup$TAG.sql
ls -la out3/backup$TAG.sql | awk '{print $5}'

echo "== 2. DELETE /me"
TOKEN=$(curl -s -H 'Content-Type: application/json' -d "$LOGIN" http://127.0.0.1:8101/tokens | python3 -c 'import json,sys;print(json.load(sys.stdin)["accessToken"])')
BODY=$(printf '{"password":"%s"}' "$PW")
printf 'DELETE /me %s\n' "$(code -X DELETE -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$BODY" http://127.0.0.1:8101/me)"
for i in $(seq 1 100); do [ "$(sql "SELECT state FROM erasures WHERE user_id = '$UID_'")" = done ] && break; sleep 0.2; done
echo "erasures: $(sql "SELECT state, attempts, name IS NULL AS name_null FROM erasures WHERE user_id = '$UID_'")"
echo "ledger:   $(sql "SELECT count(*) FROM erased_users WHERE user_id = '$UID_'" ledger)"

echo "== 3. 戻すまでの書き込み（戻すと失われる）"
FT=$(curl -s -H 'Content-Type: application/json' -d "$(printf '{"name":"%s","password":"%s"}' "$FRIEND" "$PW")" http://127.0.0.1:8101/tokens | python3 -c 'import json,sys;print(json.load(sys.stdin)["accessToken"])')
for k in 1 2 3; do code -X POST -H "Authorization: Bearer $FT" -H 'Content-Type: application/json' -d "{\"body\":\"$FRIEND の戻す前の投稿 $k\"}" http://127.0.0.1:8101/posts >/dev/null; done
TABLES="users posts likes follows uploads notifications refresh_tokens api_keys erasures"
counts() { for t in $TABLES; do printf '%s=%s ' $t "$(sql "SELECT count(*) FROM $t")"; done; echo; }
echo "戻す前: $(counts)" | tee out3/counts-before$TAG.txt
$DC exec -T db pg_dump -U app sns > out3/backup-now$TAG.sql   # 保険

echo "== 4. sns を捨てて dump から作り直す"
T0=$(now)
sql "DROP DATABASE sns WITH (FORCE)" postgres
sql "CREATE DATABASE sns OWNER app" postgres
sql "REVOKE CONNECT ON DATABASE sns FROM PUBLIC; GRANT CONNECT ON DATABASE sns TO sns_account, sns_social, sns_repl" postgres 2>&1 | tail -1
$DC exec -T db psql -q -U app -d sns -v ON_ERROR_STOP=1 < out3/backup$TAG.sql > out3/restore$TAG.log 2>&1 || echo "restore failed"
T1=$(now)
printf '戻した（%.1f 秒）\n' "$(python3 -c "print($T1-$T0)")"
echo "戻した後: $(counts)" | tee out3/counts-after$TAG.txt

echo "== 5. 戻した直後"
printf 'ログイン POST /tokens %s（%.2f 秒後）\n' "$(code -H 'Content-Type: application/json' -d "$LOGIN" http://127.0.0.1:8101/tokens)" "$(python3 -c "import time;print(time.time()-$T1)")"
printf 'users に %s\n' "$(sql "SELECT count(*) FROM users WHERE id = '$UID_'")"
for i in $(seq 1 300); do
  [ "$(sql "SELECT count(*) FROM users WHERE id = '$UID_'")" = 0 ] && break
  sleep 0.1
done
T2=$(now)
printf '消し直した: 戻してから %.1f 秒\n' "$(python3 -c "print($T2-$T1)")"
printf 'ログイン POST /tokens %s\n' "$(code -H 'Content-Type: application/json' -d "$LOGIN" http://127.0.0.1:8101/tokens)"
echo "erasures: $(sql "SELECT state, attempts, name IS NULL FROM erasures WHERE user_id = '$UID_'")"
$DC logs --no-log-prefix --since 2m api api2 2>&1 | grep -E 'erasure (requeued|done)|消し直し' | tail -6
sleep 6   # Tempo の取り込みを待つ
UPLOAD_ID=$UPLOAD bash count.sh "$NAME" "$UID_" out3/backup$TAG.sql > out3/after$TAG.txt 2>&1

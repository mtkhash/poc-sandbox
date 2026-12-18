#!/bin/sh
# day28 ステップ4: 偽の Claude（fake-claude.mjs）で、遅い・落ちた時に投稿がどうなるかを測る。
#   day028/step4.sh <MODE> <STATUS|DELAY_MS> <AI_TIMEOUT> <AI_MAX_RETRIES>
#   例: day028/step4.sh slow 15000 10s 2 / day028/step4.sh status 529 10s 2
# 終わったら api を元の設定（本物の Claude）に戻す
cd "$(dirname "$0")/../products/sns" || exit 1
mode=$1; arg=$2; timeout=$3; retries=$4
B=http://127.0.0.1:8101

if [ "$mode" = slow ]; then env="DELAY_MS=$arg"; else env="STATUS=$arg"; fi
env MODE="$mode" $env node ../../day028/fake-claude.mjs > /tmp/fake-claude.log 2>&1 &
fake=$!
AI_BASE_URL=http://host.docker.internal:8199 AI_TIMEOUT=$timeout AI_MAX_RETRIES=$retries docker compose up -d api >/dev/null 2>&1
sleep 3

T=$(curl -s -X POST $B/tokens -H 'content-type: application/json' -d '{"name":"alice","password":"password-alice"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["accessToken"])')
echo "== mode=$mode $arg timeout=$timeout retries=$retries"
curl -s -o /dev/null -w 'POST /posts: %{http_code} %{time_total}s\n' -X POST $B/posts -H "authorization: Bearer $T" -H 'content-type: application/json' -d '{"body":"偽の Claude の時の投稿"}'
curl -s -o /dev/null -w 'POST /moderations: %{http_code} %{time_total}s\n' -X POST $B/moderations -H "authorization: Bearer $T" -H 'content-type: application/json' -d '{"body":"偽の Claude の時の判定"}'
sleep 1
grep '^#' /tmp/fake-claude.log
docker compose exec -T db psql -U app -d sns -At -c "select 'moderations: ' || verdict || ' ' || model from moderations m join posts p on p.id = m.post_id where p.body = '偽の Claude の時の投稿' order by p.id desc limit 1"
docker compose logs api --since 1m | grep -E '判定せずに載せます' | tail -1 | sed -E 's/.*"err":"([^"]{0,160}).*/api log: \1/'

kill $fake
docker compose up -d api >/dev/null 2>&1

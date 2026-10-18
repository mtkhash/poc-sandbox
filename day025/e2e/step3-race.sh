#!/bin/bash
# day25 ステップ3: 期限の近いセッションで、BFF に同時にリクエストを送り、リフレッシュがぶつかるかを見る
# 前提: ACCESS_TTL=35s docker compose --profile web up -d（更新は期限の30秒前からなので、発行の5秒後から毎回更新が走る）
# 使い方: e2e/step3-race.sh <同時に送る数>
cd "$(dirname "$0")/.."
N=${1:-2}
psql() { docker compose exec -T db psql -U bff -d bff -Atc "$1"; }
# Go でログインし、BFF のセッションの行を直接作る（表のトークンは暗号化するので、node で同じ鍵を使って作る）
OUT=$(node e2e/make-session.mjs carol 35)
SID=$(echo "$OUT" | sed -n 1p)
HASH=$(printf %s "$SID" | openssl dgst -sha256 -hex | awk '{print $NF}')
psql "$(echo "$OUT" | sed -n 2p)" >/dev/null
echo "6秒待って、期限まで30秒を切らせる"; sleep 6
for i in $(seq $N); do
  curl -s -o /dev/null -w "  リクエスト$i: %{http_code} %{redirect_url}\n" -H "cookie: sid=$SID" localhost:8100/ &
done
wait
echo "BFF のセッションの行: $(psql "SELECT count(*) FROM bff_sessions WHERE sid_hash = '\\x$HASH'")"
echo "Go のリフレッシュトークン（carol の最後の鎖）:"
docker compose exec -T db psql -U app -d sns -Atc "
  SELECT '  ' || count(*) || '本, 使用済み ' || count(used_at) || ', 止めた ' || count(revoked_at) FROM refresh_tokens
  WHERE family = (SELECT family FROM refresh_tokens r JOIN users u ON u.id = r.user_id WHERE u.name = 'carol' ORDER BY r.created_at DESC LIMIT 1)"

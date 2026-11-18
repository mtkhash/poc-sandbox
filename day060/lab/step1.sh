#!/usr/bin/env bash
# day60 ステップ1: 今のまま1人を消す（モジュールのロール → superuser の DELETE）。消す前と後に、持っていた入口で呼ぶ
#   bash step1.sh   （先に node setup1.mjs > out1/setup.json と pg_dump を取っておく）
set -u
cd "$(dirname "$0")"
TAG=${TAG:-}
S=out1/setup$TAG.json
j() { python3 -c "import json;d=json.load(open('$S'));print($1)"; }
ACCESS=$(j 'd["access"]') REFRESH=$(j 'd["refresh"]') KEY=$(j 'd["apiKey"]') COOKIE=$(j 'd["cookie"]') MEDIA=$(j 'd["media"][0]["url"]')
UID_=$(cat out1/uid$TAG)
DC="docker compose -f ../../products/sns/compose.yaml"

doors() {
  printf 'JWT     GET /me           %s\n' "$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $ACCESS" http://127.0.0.1:8101/me)"
  printf 'APIキー GET /v2/me        %s\n' "$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $KEY" http://127.0.0.1:8101/v2/me)"
  printf '画像    署名付きの URL    %s\n' "$(curl -s -o /dev/null -w '%{http_code}' "$MEDIA")"
  # 画面（BFF の Cookie）。設定の画面を開き、自分の名前が出るか・ログインへ回されるか
  local out; out=$(curl -s -o out1/page.html -w '%{http_code} %{redirect_url}' -H "Cookie: $COOKIE" http://localhost:8100/settings)
  printf '画面    GET /settings     %s 名前の出現=%s\n' "$out" "$(grep -o "quit60$TAG" out1/page.html | wc -l | tr -d ' ')"
}

echo "== 消す前"; doors

echo "== モジュールのロールで消す"
for r in sns_account sns_social; do
  printf '%s: ' $r
  $DC exec -T -e PGPASSWORD=$r db psql -h 127.0.0.1 -U $r -d sns -c "DELETE FROM users WHERE id = '$UID_'" 2>&1 | tr '\n' ' '; echo
done

echo "== superuser で消す"
# 1行だけだと、外部キーの引き金の順で post_media → uploads に止められることがある（上の1回目）。投稿を先に消す
$DC exec -T db psql -U app -d sns -c '\timing on' -c "BEGIN" -c "DELETE FROM posts WHERE author_id = '$UID_'" -c "DELETE FROM users WHERE id = '$UID_'" -c "COMMIT"

echo "== 消した後"; doors
# リフレッシュトークンは、最後に1回だけ（使うと回る）
printf 'refresh POST /tokens/refresh %s\n' "$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "{\"refreshToken\":\"$REFRESH\"}" http://127.0.0.1:8101/tokens/refresh)"

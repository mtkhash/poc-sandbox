#!/bin/sh
# day54 ステップ5: 発表直後の集中。1回公開して C・D の作り置きを捨てさせ、4つを順に同時 200 本で 10 秒ずつ叩く。
# ab は 1 本目と長さの違う応答を Failed（Length）に数える。1 本目が古い版なら、作り直し後の新しい版が全部それになるので、
# 「全数 − Length」を古い版を受け取った数として出す（新しい記事の題の分だけ長さが変わる）
# 叩いている間に CMS へ届いた数を、ログの時刻で区切って数える（C → Strapi の /api/articles、D → nginx の wp-json）
#   sh step5.sh [top|article] [A B C D]
set -eu
cd "$(dirname "$0")"
KIND=${1:-top}; shift || true
SITES=${*:-A B C D}
NET=day54_default
W=$(node -p 'require("./data/out/strapi-tokens.json")["day54-writer"]')
WP=$(cat data/out/wp-app-password.txt)
S=$(date +%s)
TITLE="発表S5-$S"

# 公開（Strapi と WordPress に同じ題で1本ずつ）
curl -s -o /dev/null -H "Authorization: Bearer $W" -H 'content-type: application/json' -X POST localhost:5410/api/articles \
  -d "{\"data\":{\"title\":\"$TITLE\",\"slug\":\"t-s5-$S\",\"category\":\"news\",\"date\":\"$(date -u +%F)\",\"body\":\"発表の直後を測る。\"}}"
curl -s -o /dev/null -u "admin:$WP" -H 'content-type: application/json' -X POST localhost:5401/wp-json/wp/v2/posts \
  -d "{\"title\":\"$TITLE\",\"slug\":\"t-s5-$S\",\"status\":\"publish\",\"categories\":[2],\"content\":\"<p>発表の直後を測る。</p>\"}"
sleep 15  # Webhook と B のビルドを待つ（6 秒では A を叩く間に B のビルドが走り、A が 51 req/s に落ちた）。C・D は捨てたまま、まだ誰も来ていない

for s in $SITES; do
  case $s in
    A) host=wpweb; hdr="Host: localhost:5401" ;;
    B) host=astro; hdr="X-Day: 54" ;;
    C) host=next-strapi:3000; hdr="X-Day: 54" ;;
    D) host=next-wp:3000; hdr="X-Day: 54" ;;
  esac
  path=/; [ "$KIND" = article ] && path=/news/t-s5-$S/
  t1=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  out=$(docker run --rm --network $NET httpd:2.4-alpine ab -q -c 200 -t 10 -n 1000000 -s 30 -H "$hdr" "http://$host$path" 2>&1)
  sleep 1
  t2=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  strapi=$(docker compose logs --since "$t1" --until "$t2" strapi 2>&1 | grep -c 'GET /api/articles' || true)
  wpjson=$(docker compose logs --since "$t1" --until "$t2" wpweb 2>&1 | grep -c 'wp-json' || true)
  php=$(docker compose logs --since "$t1" --until "$t2" wpweb 2>&1 | grep -c -v -E 'wp-json|wp-cron|wp-content' || true)
  seen=$(docker run --rm --network $NET curlimages/curl:8.17.0 -s -H "$hdr" "http://$host$path" | grep -c "$TITLE" || true)
  echo "$out" | awk -v s="$s" -v k="$KIND" -v st="$strapi" -v wj="$wpjson" -v ph="$php" -v seen="$seen" '
    /Complete requests/ {n=$3} /Failed requests/ {f=$3} /\(Connect:/ {for (i=1;i<=NF;i++) if ($i=="Length:") {l=$(i+1); sub(",","",l)}} /Non-2xx/ {x=$3} /Requests per second/ {r=$4}
    /^  50%/ {p50=$2} /^  99%/ {p99=$2} /^ 100%/ {mx=$2}
    END {printf "%s %s %s req/s n=%s 古い版=%s failed=%s non2xx=%s p50=%sms p99=%sms max=%sms | Strapi %s・wp-json %s・nginx の WP %s | 終わりに新しい記事 %s\n", s, k, r, n, (l > 0 ? n - l : "-"), f, x+0, p50, p99, mx, st, wj, ph, seen}'
done

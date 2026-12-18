#!/bin/sh
# day54 ステップ1: 4つの構成の見る時の速さ。Docker のネットワークの中から打つ
# （ホストからだと Docker Desktop のポートの中継を通り、それが B の上限になる）
#   sh step1.sh ttfb   … 3つの URL を 21 回ずつ。2回目以降の TTFB の中央値（ms）
#   sh step1.sh ab     … 記事のページを同時 20 本で。req/s と p50・p99
#   sh step1.sh cold   … 作り置き・OPcache を空にした直後の1回目
set -eu
NET=day54_default
TARGETS="A=wpweb:80 B=astro:80 C=next-strapi:3000 D=next-wp:3000"
curlc() { docker run --rm --network $NET curlimages/curl:8.17.0 "$@"; }
# WordPress は登録した URL（localhost:5401）と違う Host で来ると、301 で飛ばす（redirect_canonical）。
# ab は 301 を失敗に数えないので、1回目はこれに気づかず 301 を測っていた。A だけ Host を付ける
hdr() { [ "$1" = A ] && echo "Host: localhost:5401" || echo "X-Day: 54"; }

case "${1:-ttfb}" in
ttfb)
  for t in $TARGETS; do
    name=${t%%=*}; host=${t#*=}
    for u in / /news/ /news/news-050/; do
      # 1つのコンテナの中で 21 回送る（コンテナの起動の時間を入れない）
      v=$(curlc sh -c "for i in \$(seq 21); do curl -s -o /dev/null -H '$(hdr $name)' -w '%{http_code} %{time_starttransfer}\n' http://$host$u; done" \
        | tail -n 20 | awk '$1 != 200 {bad++} {print $2} END {if (bad) print "NOT200=" bad > "/dev/stderr"}' | sort -n | awk '{a[NR]=$1} END {printf "%.1f", (a[10]+a[11])/2*1000}')
      echo "$name $u ${v}ms"
    done
  done ;;
ab)
  for t in $TARGETS; do
    name=${t%%=*}; host=${t#*=}
    n=5000; [ "$name" = A ] && n=1000
    docker run --rm --network $NET httpd:2.4-alpine ab -q -n $n -c 20 -H "$(hdr $name)" "http://$host/news/news-050/" 2>&1 \
      | awk -v n="$name" '/Requests per second/ {r=$4} /Failed requests/ {f=$3} /Non-2xx/ {x=$3} /^  50%/ {p50=$2} /^  99%/ {p99=$2} END {printf "%s %s req/s failed=%s non2xx=%s p50=%sms p99=%sms\n", n, r, f, x+0, p50, p99}'
  done ;;
cold)
  # A: php-fpm を再起動して OPcache（PHP のコードの作り置き）を空にした直後
  docker compose restart wp >/dev/null 2>&1; sleep 2
  echo "A $(curlc -s -o /dev/null -H "$(hdr A)" -w '%{http_code} %{time_starttransfer}' http://wpweb/news/news-050/)s (OPcache 空) → 2回目 $(curlc -s -o /dev/null -H "$(hdr A)" -w '%{http_code} %{time_starttransfer}' http://wpweb/news/news-050/)s"
  # C・D: 名札 articles の作り置きを捨てた直後。末尾の / がないと trailingSlash で 308 になり、
  # curl はリダイレクトを追わないので何も捨てない（1回目はこれで、捨てたつもりで HIT を測っていた）
  for t in C=next-strapi:3000 D=next-wp:3000; do
    name=${t%%=*}; host=${t#*=}
    curlc sh -c "curl -s -o /dev/null -X POST -H 'x-revalidate-secret: local-revalidate-secret' http://$host/api/revalidate/
      a=\$(curl -s -o /dev/null -w '%{time_starttransfer}' http://$host/news/news-050/)
      b=\$(curl -s -o /dev/null -w '%{time_starttransfer}' http://$host/news/news-050/)
      echo \"$name \${a}s (作り置きを捨てた直後) → 2回目 \${b}s\""
  done ;;
esac

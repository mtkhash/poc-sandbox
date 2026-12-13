#!/bin/sh
# day84 ステップ3: トップページの状態と generator、php コンテナのイメージの版
curl -s -o /tmp/step3-top.html -w 'status=%{http_code}\n' "http://localhost:8086${1:-/}"
grep -o '<meta name="generator"[^>]*>' /tmp/step3-top.html
cd "$(dirname "$0")/../wp" && # イメージが持つ本体（初回にボリュームへコピーする元）と、ボリュームで動いている本体の版
echo "image=$(docker compose -p day84old exec -T php grep -o "wp_version = '[^']*'" /usr/src/wordpress/wp-includes/version.php)"
echo "volume=$(docker compose -p day84old exec -T php grep -o "wp_version = '[^']*'" /var/www/html/wp-includes/version.php)"

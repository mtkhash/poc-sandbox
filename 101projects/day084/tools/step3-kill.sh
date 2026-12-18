#!/bin/sh
# day84 ステップ3: プラグインの更新の途中（.maintenance ができた瞬間）で wp-cli のコンテナを止め、後の状態を見る
cd "$(dirname "$0")/../wp" || exit 1
WP_PORT=8086 WP_ENV=local docker compose -p day84old run --rm --name day84old-cli-kill cli wp plugin update classic-editor >/tmp/step3-kill.log 2>&1 &
i=0
until docker compose -p day84old exec -T php test -e /var/www/html/.maintenance; do
  i=$((i+1)); [ $i -gt 200 ] && { echo "no .maintenance"; exit 1; }
done
docker kill day84old-cli-kill >/dev/null && echo "killed after $i checks"
wait
echo "--- wp-cli の出力"; cat /tmp/step3-kill.log
echo "--- .maintenance"; docker compose -p day84old exec -T php sh -c 'cat /var/www/html/.maintenance; echo; ls /var/www/html/wp-content/plugins/ /var/www/html/wp-content/upgrade/ 2>&1'
for p in / /wp-admin/ /wp-login.php; do curl -s -o /dev/null -w "$p %{http_code}\n" "http://localhost:8086$p"; done

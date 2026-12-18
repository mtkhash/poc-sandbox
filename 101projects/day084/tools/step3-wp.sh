#!/bin/sh
# day84 ステップ3: 古い版で立てた別の WordPress（-p day84old、8086）に wp-cli を打つ
# 使い方: WP_IMAGE=wordpress:6.8-php8.4-fpm ./tools/step3-wp.sh core version
cd "$(dirname "$0")/../wp" || exit 1
WP_PORT=8086 WP_ENV=local exec docker compose -p day84old run --rm cli wp "$@"

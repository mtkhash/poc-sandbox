#!/bin/sh
# day77 ステップ3: SENTRY_DSN（https://<公開鍵>@o<組織ID>.ingest.us.sentry.io/<プロジェクトID>）を分解して、
# Collector の otlphttp/sentry の設定の断片を /conf/sentry.yaml に書く。busybox のコンテナで動かす。
# 鍵や ID は画面に出さない
set -eu
rest=${SENTRY_DSN#https://}
key=${rest%%@*}
hp=${rest#*@}
host=${hp%%/*}
proj=${hp##*/}
if [ -z "$key" ] || [ -z "$host" ] || [ -z "$proj" ] || [ "$key" = "$rest" ]; then
  echo "SENTRY_DSN の形が違います"
  exit 1
fi
printf 'exporters:\n  otlphttp/sentry:\n    endpoint: https://%s/api/%s/integration/otlp\n    headers:\n      x-sentry-auth: "sentry sentry_key=%s"\n    compression: gzip\n    encoding: proto\n' \
  "$host" "$proj" "$key" > /conf/sentry.yaml
chmod 644 /conf/sentry.yaml
echo "sentry.yaml を書きました（送り先の末尾: ${host#*.}）"

#!/usr/bin/env bash
# day63 ステップ3: PHP-FPM（既定・persistent）と Puma に、同時 50 本で 200 リクエスト。
# persistent と Puma の接続は開いたまま残るので、計測ごとに php・puma を起こし直す
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day63-pg-1 alpine:3 /probe http)
fresh() { docker compose --profile apps restart php puma >/dev/null 2>&1; sleep 3; }
for i in 1 2 3; do
  echo "--- $i"
  fresh; echo "PHP 既定      : $("${P[@]}" http://web/ 50 200)"
  fresh; echo "PHP persistent: $("${P[@]}" 'http://web/?persistent=1' 50 200)"
  fresh; echo "Puma          : $("${P[@]}" http://puma:9292/ 50 200)"
done

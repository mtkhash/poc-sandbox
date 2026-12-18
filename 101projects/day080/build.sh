#!/bin/sh
# 各ページを別々にビルドする（day80）
set -e
rm -rf dist
for p in ${PAGES:-index three r3f shader-cpu shader-gl shader-three shader-worker text lenis motion}; do PAGE=$p npx vite build --logLevel warn; done
# JS の量: 生・gzip・brotli
for f in dist/*/assets/*.js; do
  printf '%s raw=%d gzip=%d br=%d\n' "$f" "$(wc -c <"$f")" "$(gzip -9c "$f" | wc -c)" "$(brotli -c "$f" 2>/dev/null | wc -c)"
done

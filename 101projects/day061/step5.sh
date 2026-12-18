#!/usr/bin/env bash
# day61 ステップ5: DSN の項目ごとの違い（probe/dsn.go）
cd "$(dirname "$0")"
docker run --rm -v "$PWD/probe/probe-linux:/probe" --network day61_default alpine:3 /probe step5

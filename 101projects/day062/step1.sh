#!/usr/bin/env bash
# day62 ステップ1: 平文の接続1本（127.0.0.1・trust）を最初から最後まで捕まえる
cd "$(dirname "$0")"
./cap.sh step1 day62-pg-1 5432 docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day62-pg-1 alpine:3 \
  /probe simple "host=127.0.0.1 user=app dbname=lab sslmode=disable"
echo "--- パケット（向き・TCP のフラグ・中身の長さ・メッセージ）"
./ts.sh step1 -T fields -E separator='|' -e frame.number -e tcp.srcport -e tcp.flags.str -e tcp.len -e pgsql.type

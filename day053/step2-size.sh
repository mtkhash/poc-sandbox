#!/bin/sh
# ステップ2: 入れた後のディスク。Loki は flush でメモリのチャンクを書き出してから測る
curl -s -X POST 'localhost:9253/logs-generic.otel-default/_flush' >/dev/null
echo "ES flush後  $(curl -s 'localhost:9253/_cat/shards/logs-generic.otel-default?h=prirep,docs,store,segments.count&bytes=mb' | grep ' *p')"
curl -s -X POST 'localhost:9253/logs-generic.otel-default/_forcemerge?max_num_segments=1' >/dev/null
echo "ES マージ後 $(curl -s 'localhost:9253/_cat/shards/logs-generic.otel-default?h=prirep,docs,store,segments.count&bytes=mb' | grep ' *p')"
curl -s -X POST localhost:3153/flush >/dev/null
sleep 8
docker compose exec -T lgtm sh -c 'cd /data/loki && du -sm chunks tsdb-* wal 2>/dev/null; find chunks -type f | wc -l'

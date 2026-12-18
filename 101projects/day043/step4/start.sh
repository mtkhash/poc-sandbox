#!/bin/bash
# 台ごとの値（名前・タグ）を足して Patroni を起動する。Patroni が initdb・basebackup・postgres の起動と停止を受け持つ
set -e
cp /etc/patroni.yml /tmp/patroni.yml
cat >> /tmp/patroni.yml <<YAML
name: $NAME
restapi:
  listen: 0.0.0.0:8008
  connect_address: $NAME:8008
tags:
  nofailover: ${NOFAILOVER:-false}
  nosync: ${NOFAILOVER:-false}
YAML
sed -i "s/__CONNECT__/$NAME:5432/" /tmp/patroni.yml
exec patroni /tmp/patroni.yml

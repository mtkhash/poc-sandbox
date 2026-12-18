#!/usr/bin/env bash
# day63 ステップ1: database/sql の既定（MaxIdleConns=2）と、取っておく数を 50 にした時。50本の同時を10回
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day63-pg-1 alpine:3 /probe)
for i in 1 2 3; do echo "--- $i"; echo "既定      : $("${P[@]}" idle -1)"; echo "Idle=50   : $("${P[@]}" idle 50)"; done

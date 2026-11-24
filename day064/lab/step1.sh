#!/bin/sh
# day64 ステップ1: 1台の構成（--profile web）で部品を1つずつ kill し、画面の6つの操作を流す。戻してからもう一度流す。2回ずつ
#   ./step1.sh > out1.jsonl
cd "$(dirname "$0")"
SNS=../../products/sns
for rep in 1 2; do
  for c in edge web api db storage mailpit; do
    (cd $SNS && docker compose --profile web kill "$c" >/dev/null 2>&1)
    sleep 1
    node check.mjs "$c-$rep"
    t0=$(date +%s)
    (cd $SNS && docker compose --profile web up -d --wait >/dev/null 2>&1)
    echo "{\"label\":\"$c-$rep\",\"op\":\"up\",\"sec\":$(( $(date +%s) - t0 ))}"
    node check.mjs "$c-$rep-back"
  done
done

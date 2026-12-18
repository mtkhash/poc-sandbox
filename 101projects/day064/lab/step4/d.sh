#!/bin/bash
# day64 ステップ4 D: 直した web（作り置きに 5xx を入れない）で cold・warm を2回ずつ、比べとして直す前のイメージで cold・warm を1回ずつ
#   ./d.sh <直す前の web のイメージ ID>  >> outD.jsonl
cd "$(dirname "$0")"; . ./env4.sh
SNS=../../../products/sns
NEW=$(docker image inspect sns-web --format '{{.Id}}')
use() { docker tag "$1" sns-web; docker tag "$1" sns-web2; (cd $SNS && docker compose up -d --wait --no-build web web2 >/dev/null 2>&1); sleep 3; }
use "$NEW"
for rep in 1 2; do for m in cold warm; do node d.mjs $m new-$rep; done; done
use "$1"
for m in cold warm; do node d.mjs $m old-1; done
use "$NEW"

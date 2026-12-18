#!/usr/bin/env bash
# day60 ステップ6: 2段目を有効にした時、ほかのセッションが止まるか（直す前と後で同じものを流す）
#   TAG=x LABEL=before bash step6.sh   （TAG は毎回替える。利用者 mfa60{TAG}・mfa60{TAG}t0〜14・mfa60{TAG}ui を作る）
set -eu
cd "$(dirname "$0")"
TAG=${TAG:?} LABEL=${LABEL:?}
mkdir -p out6
TAG=$TAG node step6.mjs api | tee out6/api-$LABEL.json
TAG=$TAG N=${N:-15} node step6.mjs time | tee out6/time-$LABEL.json
TAG=$TAG node step6.mjs ui | tee out6/ui-$LABEL.json

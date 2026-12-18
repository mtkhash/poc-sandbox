#!/bin/bash
# day59 ステップ3 の取り直し: 1台目が edge に戻るのを待ってから（ROLL_WAIT=11）2台目を止める
set -e
cd "$(dirname "$0")"
export ROLL_WAIT=11 DUR=50s
for r in 1 2; do
  bash step3.sh 2fw-$r two
  LAB_WEB_SHUTDOWN=plain bash step3.sh 3w-$r two sse
  bash step3.sh 4w-$r two sse
done
WEB_STOP_GRACE=30s bash step3.sh 4wg30-1 two sse
python3 stats3.py out3/*-* > out3/result.txt

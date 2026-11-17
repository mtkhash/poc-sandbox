#!/bin/bash
# day59 ステップ3 の全条件。plain = 直す前（使い回しの接続も SSE も閉じない）、既定 = 直した後
set -e
cd "$(dirname "$0")"
for r in 1 2; do
  LAB_WEB_SHUTDOWN=plain bash step3.sh 1-$r single
  bash step3.sh 1f-$r single
  LAB_WEB_SHUTDOWN=plain bash step3.sh 2-$r two
  bash step3.sh 2f-$r two
  LAB_WEB_SHUTDOWN=plain bash step3.sh 3-$r two sse
  bash step3.sh 4-$r two sse
done
WEB_STOP_GRACE=30s bash step3.sh 4g30-1 two sse
python3 stats3.py out3/*-* > out3/result.txt

#!/bin/bash
# day64 ステップ4 C: primary（db）を落とし、40 秒の間 check.mjs を繰り返す。 ./c.sh <ラベル> <STALE>  >> outC.jsonl
#   TOKEN_GEN_TTL=5s、TOKEN_GEN_STALE=<STALE>。BFF のセッションは Cookie（env4.sh）。各行に t（kill からの秒）を足す
cd "$(dirname "$0")"; . ./env4.sh
export TOKEN_GEN_TTL=5s TOKEN_GEN_STALE=$2
L=$1
SNS=../../../products/sns
(cd $SNS && docker compose up -d --wait --no-build >/dev/null 2>&1)
# Cookie のセッションは、リフレッシュで組が替わる。古い state.json を使い回すと鎖が止まるので、毎回ログインし直す
(cd .. && SPOF_FROM=31 SPOF_POOL=30 node setup.mjs >/dev/null)
(cd .. && node check.mjs "$L-before") | sed 's/^{/{"t":-1,/'
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
(cd $SNS && docker compose kill db >/dev/null 2>&1)
t0=$(date +%s)
while [ $(( $(date +%s) - t0 )) -lt 40 ]; do
  t=$(( $(date +%s) - t0 ))
  (cd .. && node check.mjs "$L") | sed "s/^{/{\"t\":$t,/"
done
mkdir -p logs4; for s in api api2 web web2; do docker logs --timestamps --since "$since" sns-$s-1 > logs4/$L.$s.log 2>&1; done
u0=$(date +%s)
(cd $SNS && docker compose up -d --wait --no-build >/dev/null 2>&1)
echo "{\"label\":\"$L\",\"op\":\"up\",\"sec\":$(( $(date +%s) - u0 ))}"
(cd .. && node check.mjs "$L-back")

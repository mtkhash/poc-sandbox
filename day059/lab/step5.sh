#!/bin/bash
# day59 ステップ5: CSP_MODE を替えて web を起こし直し、step5.mjs で画面を見る。記録は out5/<ラベル>/
#   bash step5.sh <ラベル> <off|report|enforce>   （LAB_XSS=1 で、本文を HTML として描く）
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
label=$1; mode=$2; out=out5/$label
rm -rf $out; mkdir -p $out
export LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 ANTHROPIC_API_KEY= CSP_MODE=$mode LAB_XSS=1 CSP_REPORT_TO=${CSP_REPORT_TO:-0}
(cd $SNS && docker compose --profile web up -d --wait --force-recreate web edge >/dev/null 2>&1)
for i in 1 2 3; do curl -s -o /dev/null http://localhost:8100/login; done
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
node step5.mjs $label > $out/pages.ndjson
# report-to（Reporting API）はまとめて遅れて届くので、少し待つ
sleep ${REPORT_WAIT:-5}
docker logs --since $since sns-web-1 2>&1 | grep '"csp violation"' > $out/reports.ndjson || true
docker logs --since $since sns-edge-1 2>&1 | grep -c '/xss-ran' > $out/xss-ran.txt || true
cat $out/pages.ndjson; echo "reports: $(wc -l < $out/reports.ndjson)  xss-ran(edge): $(cat $out/xss-ran.txt)"

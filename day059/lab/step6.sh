#!/bin/bash
# day59 ステップ6 (1): 本文の上限をどの層で断るか。条件ごとに起こし直し、画面（step6.mjs）と curl で 20KB・2MB を送る
#   bash step6.sh <ラベル>   上限は呼ぶ側の環境変数（EDGE_MAX_BODY・LAB_ACTION_BODY_LIMIT・LAB_MAX_BODY）。記録は out6/<ラベル>/
set -e
cd "$(dirname "$0")"
SNS=../../products/sns
label=$1; out=out6/$label
rm -rf $out; mkdir -p $out
# Claude の判定は切る。ログインを何度もするので回数の上限を上げる
export ANTHROPIC_API_KEY= LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000
export EDGE_MAX_BODY=${EDGE_MAX_BODY:-1m} LAB_ACTION_BODY_LIMIT=${LAB_ACTION_BODY_LIMIT:-} LAB_MAX_BODY=${LAB_MAX_BODY:-16384}
echo "EDGE_MAX_BODY=$EDGE_MAX_BODY LAB_ACTION_BODY_LIMIT=$LAB_ACTION_BODY_LIMIT LAB_MAX_BODY=$LAB_MAX_BODY" > $out/env.txt
(cd $SNS && docker compose --profile web build web >/dev/null 2>&1 && docker compose --profile web up -d --wait --force-recreate api web edge >/dev/null 2>&1)
sleep 1
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
node step6.mjs body $label 20480 > $out/body.json
# curl で edge に直に（Server Action の形ではない、ただの POST）。20KB・2MB
head -c 20480 /dev/zero | tr '\0' 'a' > $out/20k.bin
head -c 2097152 /dev/zero | tr '\0' 'a' > $out/2m.bin
for f in 20k 2m; do
  curl -s -o $out/curl-$f.body -D $out/curl-$f.head -w "code=%{http_code} up=%{size_upload} time=%{time_total}\n" \
    -H "Content-Type: application/json" --data-binary @$out/$f.bin http://127.0.0.1:8100/api/csp-report >> $out/curl.txt
  # Go に直（:8101 の /posts、トークンなし）
  curl -s -o $out/go-$f.body -w "go code=%{http_code} up=%{size_upload} time=%{time_total}\n" \
    -H "Content-Type: application/json" --data-binary @$out/$f.bin http://127.0.0.1:8101/posts >> $out/curl.txt
done
rm -f $out/*.bin
sleep 1
for s in edge web api; do (cd $SNS && docker compose logs --since $since $s) > $out/$s.log 2>&1; done
cat $out/body.json; cat $out/curl.txt

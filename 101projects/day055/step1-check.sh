#!/bin/sh
# day55 ステップ1: 置かれた物の一覧・CORS の事前の問い合わせ・期限で消す決まり（手元の RustFS、9100）
export AWS_ACCESS_KEY_ID=local-only-storage-key AWS_SECRET_ACCESS_KEY=local-only-storage-secret-sns AWS_DEFAULT_REGION=us-east-1
S3="aws --endpoint-url http://localhost:9100 s3api"

echo "## 置かれた物（キー・バイト数）"
$S3 list-objects-v2 --bucket sns-incoming --query 'Contents[].[Key,Size]' --output text

for o in http://localhost:8100 http://other.localhost:8100; do
  echo "## CORS の事前の問い合わせ（Origin: $o）"
  curl -s -o /dev/null -D - -X OPTIONS "http://localhost:9100/sns-incoming/x" \
    -H "Origin: $o" -H "Access-Control-Request-Method: PUT" -H "Access-Control-Request-Headers: content-type" |
    grep -i -E "^HTTP|access-control"
done

echo "## 期限で消す決まり"
$S3 get-bucket-lifecycle-configuration --bucket sns-incoming --output json

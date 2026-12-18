#!/bin/sh
# day95 ステップ1: Easy DKIM の CNAME を Route53 に置き、SES が SUCCESS にするまでの秒数を測る
# 使い方: dkim-wait.sh <SES が返した tokens の JSON>
set -eu
ZONE=$(aws route53 list-hosted-zones-by-name --dns-name mtkhash.com --query 'HostedZones[0].Id' --output text)
CHANGES=$(python3 -c 'import json,sys
t=json.load(open(sys.argv[1]))["tokens"]
print(json.dumps({"Changes":[{"Action":"UPSERT","ResourceRecordSet":{"Name":f"{x}._domainkey.mtkhash.com","Type":"CNAME","TTL":300,"ResourceRecords":[{"Value":f"{x}.dkim.amazonses.com"}]}} for x in t]}))' "$1")
aws route53 change-resource-record-sets --hosted-zone-id "$ZONE" --change-batch "$CHANGES" --query ChangeInfo.Status --output text
T0=$(date +%s); echo "put=$(date -u +%T)"
while :; do
  S=$(aws sesv2 get-email-identity --region ap-northeast-1 --email-identity mtkhash.com --query DkimAttributes.Status --output text)
  E=$(( $(date +%s) - T0 )); echo "t=${E}s status=$S"
  [ "$S" = SUCCESS ] || [ "$S" = FAILED ] && break
  sleep 10
done

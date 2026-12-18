#!/bin/sh
# day95 ステップ2: 設定を変えながら inbox.mtkhash.com（SES の受信 → S3）に送り、届いたヘッダーの SPF・DKIM・DMARC を読む
# 使い方: step2.sh <バケット> <SMTP の資格情報の env ファイル> <sendtime の linux バイナリ>
set -eu
B=$1 ENVF=$2 BIN=$3 R=ap-northeast-1
ZONE=$(aws route53 list-hosted-zones-by-name --dns-name mtkhash.com --query 'HostedZones[0].Id' --output text)
rr() { # rr ACTION NAME TYPE VALUE
  aws route53 change-resource-record-sets --hosted-zone-id "$ZONE" --change-batch "{\"Changes\":[{\"Action\":\"$1\",\"ResourceRecordSet\":{\"Name\":\"$2\",\"Type\":\"$3\",\"TTL\":60,\"ResourceRecords\":[{\"Value\":$(printf '%s' "$4" | python3 -c 'import json,sys;print(json.dumps(sys.stdin.read()))')}]}}]}" --query ChangeInfo.Id --output text |
    xargs -I{} aws route53 wait resource-record-sets-changed --id {}
}
send() { # send ラベル
  docker run --rm --network sns_default --env-file "$ENVF" -v "$BIN":/sendtime:ro alpine:3.20 \
    /sendtime -addr email-smtp.ap-northeast-1.amazonaws.com:587 -from no-reply@mtkhash.com -to "check+$1@inbox.mtkhash.com" -n 1 >/dev/null
  T0=$(date +%s)
  while :; do
    for k in $(aws s3api list-objects-v2 --bucket "$B" --prefix in/ --query 'Contents[].Key' --output text); do
      [ "$k" = None ] && continue
      aws s3 cp "s3://$B/$k" - 2>/dev/null | grep -q "check+$1@" && { KEY=$k; break 2; }
    done
    sleep 3
  done
  echo "=== $1（送ってから S3 まで $(( $(date +%s) - T0 ))s）"
  aws s3 cp "s3://$B/$KEY" - | python3 -c '
import sys,email,re
m=email.message_from_bytes(sys.stdin.buffer.read())
print("Return-Path:", m["Return-Path"])
for s in m.get_all("DKIM-Signature") or []: print("DKIM-Signature d=", re.search(r"d=([^;\s]+)", s).group(1))
for a in m.get_all("Authentication-Results") or []: print("Authentication-Results:", " ".join(a.split()))'
}
echo "--- B: DKIM あり・MAIL FROM 既定・_dmarc p=reject"
rr UPSERT _dmarc.mtkhash.com TXT '"v=DMARC1; p=reject"'
send B
echo "--- C: DKIM の署名を止める"
aws sesv2 put-email-identity-dkim-attributes --region $R --email-identity mtkhash.com --no-signing-enabled
sleep 30; send C
echo "--- D: 独自の MAIL FROM bounce.mtkhash.com（DKIM は止めたまま）"
rr UPSERT bounce.mtkhash.com MX "10 feedback-smtp.$R.amazonses.com"
rr UPSERT bounce.mtkhash.com TXT '"v=spf1 include:amazonses.com -all"'
aws sesv2 put-email-identity-mail-from-attributes --region $R --email-identity mtkhash.com --mail-from-domain bounce.mtkhash.com --behavior-on-mx-failure USE_DEFAULT_VALUE
T0=$(date +%s); until [ "$(aws sesv2 get-email-identity --region $R --email-identity mtkhash.com --query MailFromAttributes.MailFromDomainStatus --output text)" = SUCCESS ]; do sleep 10; done
echo "MAIL FROM の SUCCESS まで $(( $(date +%s) - T0 ))s"
send D
echo "--- 戻す: DKIM の署名を戻す（MAIL FROM と _dmarc は残す）"
aws sesv2 put-email-identity-dkim-attributes --region $R --email-identity mtkhash.com --signing-enabled
sleep 30; send E
echo "--- A: _dmarc を消す（DKIM あり・独自の MAIL FROM）"
rr DELETE _dmarc.mtkhash.com TXT '"v=DMARC1; p=reject"'
sleep 70; send A
rr UPSERT _dmarc.mtkhash.com TXT '"v=DMARC1; p=reject"'
echo done

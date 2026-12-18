#!/bin/sh
# day95 ステップ3: bounce@・complaint@・suppressionlist@（mailbox simulator）に送り、知らせが SQS に入るまでを測る
# 差 = SQS の SentTimestamp − 知らせの中の mail.timestamp（SES が受け付けた時刻）。どちらも AWS の時計
# 使い方: step3-latency.sh <キューの URL> <SMTP の env> <sendtime の linux バイナリ> <回数>
set -eu
Q=$1 ENVF=$2 BIN=$3 N=$4
i=1
while [ $i -le "$N" ]; do # macOS の seq 0 は「1 0」を出すので使わない
  for a in bounce complaint suppressionlist; do
    docker run --rm --network sns_default --env-file "$ENVF" -v "$BIN":/sendtime:ro alpine:3.20 \
      /sendtime -addr email-smtp.ap-northeast-1.amazonaws.com:587 -from no-reply@mtkhash.com -to "$a+r$i@simulator.amazonses.com" -n 1 >/dev/null
  done
  i=$((i+1))
done
sleep 30
# 1 回の受け取りで全部が返るとは限らないので、空が 3 回続くまで取る。取ったものは消す
python3 - "$Q" <<'PY'
import sys,json,subprocess,datetime
q=sys.argv[1]; empty=0; seen=set()
aws=lambda *a: subprocess.run(["aws","sqs",*a,"--region","ap-northeast-1","--queue-url",q,"--output","json"],check=True,capture_output=True,text=True).stdout
while empty<3:
    out=aws("receive-message","--max-number-of-messages","10","--wait-time-seconds","10","--attribute-names","SentTimestamp")
    ms=json.loads(out)["Messages"] if out.strip() else []
    if not ms: empty+=1; continue
    empty=0
    for m in ms:
        aws("delete-message","--receipt-handle",m["ReceiptHandle"])
        if m["MessageId"] in seen: continue
        seen.add(m["MessageId"])
        b=json.loads(m["Body"]); t=b["notificationType"]; d=b.get("bounce") or b.get("complaint")
        acc=datetime.datetime.strptime(b["mail"]["timestamp"],"%Y-%m-%dT%H:%M:%S.%fZ").replace(tzinfo=datetime.timezone.utc).timestamp()
        sub=f'{d["bounceType"]}/{d["bounceSubType"]}' if t=="Bounce" else d.get("complaintFeedbackType","-")
        print(f'{b["mail"]["destination"][0]:42s} {t:9s} {sub:30s} {int(m["Attributes"]["SentTimestamp"])/1000-acc:6.2f}s')
PY

#!/bin/sh
# Cloud Trace のトレースの数と、Cloud Monitoring の request_count（状態コードごと）を出す（day77 ステップ1）
P=$(grep project_id "$(dirname "$0")/terraform.tfvars" | cut -d'"' -f2)
T=$(gcloud auth print-access-token); S=$(date -u -v-${1:-30}M +%FT%TZ); E=$(date -u +%FT%TZ)
curl -s -H "Authorization: Bearer $T" "https://cloudtrace.googleapis.com/v1/projects/$P/traces?startTime=$S&endTime=$E&view=COMPLETE&pageSize=200" | python3 -c '
import json,sys; d=json.load(sys.stdin); tr=d.get("traces",[]); print("traces:",len(tr))
for t in tr[:5]:
  for s in t["spans"]: print("  ",s["name"],s.get("labels",{}).get("/http/status_code"))'
curl -s -H "Authorization: Bearer $T" "https://monitoring.googleapis.com/v3/projects/$P/timeSeries?filter=metric.type%3D%22run.googleapis.com%2Frequest_count%22%20AND%20resource.labels.service_name%3D%22qr-api%22&interval.startTime=$S&interval.endTime=$E&aggregation.alignmentPeriod=3600s&aggregation.perSeriesAligner=ALIGN_SUM&aggregation.crossSeriesReducer=REDUCE_SUM&aggregation.groupByFields=metric.labels.response_code" | python3 -c '
import json,sys; d=json.load(sys.stdin)
for s in d.get("timeSeries",[]): print("request_count",s["metric"]["labels"]["response_code"], sum(int(p["value"]["int64Value"]) for p in s["points"]))'

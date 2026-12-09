"""day77 ステップ2: 期間 [start, end]（エポック秒）に届いたスパン・トレース・ログを、Elasticsearch と LGTM（Tempo・Loki）で数える
  python3 count.py <start> <end>
ES は @timestamp（スパンの始まり）、Tempo はトレースの始まり、Loki はログの時刻で期間を切る"""
import json, sys, urllib.request, urllib.parse, random

ES = "http://127.0.0.1:9277"
TEMPO = "http://127.0.0.1:3200"
GRAFANA = "http://127.0.0.1:3000"
start, end = int(sys.argv[1]), int(sys.argv[2])

def get(url, body=None):
    req = urllib.request.Request(url, data=json.dumps(body).encode() if body else None,
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r)

rng = {"range": {"@timestamp": {"gte": start * 1000, "lte": end * 1000, "format": "epoch_millis"}}}
es = get(f"{ES}/traces-*/_search", {"size": 0, "query": rng, "aggs": {
    "t": {"terms": {"field": "trace_id", "size": 10000}},
    "svc": {"terms": {"field": "resource.attributes.service.name"}}}})
es_tr = {b["key"]: b["doc_count"] for b in es["aggregations"]["t"]["buckets"]}
es_svc = {b["key"]: b["doc_count"] for b in es["aggregations"]["svc"]["buckets"]}
es_logs = get(f"{ES}/logs-*/_count", {"query": rng})["count"]

q = urllib.parse.urlencode({"q": "{}", "start": start, "end": end, "limit": 10000, "spss": 1})
tempo_ids = {t["traceID"].rjust(32, "0") for t in get(f"{TEMPO}/api/search?{q}").get("traces", [])}

def tempo_spans(tid):
    try:
        d = get(f"{TEMPO}/api/v2/traces/{tid}")
    except Exception:
        return 0
    return sum(len(ss.get("spans", [])) for b in d.get("trace", {}).get("resourceSpans", []) for ss in b.get("scopeSpans", []))

tempo_span_total = sum(tempo_spans(t) for t in tempo_ids)
lq = urllib.parse.urlencode({"query": f'sum(count_over_time({{service_name=~".+"}}[{end - start}s]))', "time": end})
loki = get(f"{GRAFANA}/api/datasources/proxy/uid/loki/loki/api/v1/query?{lq}")["data"]["result"]
loki_logs = int(loki[0]["value"][1]) if loki else 0

both = set(es_tr) & tempo_ids
sample = random.sample(sorted(es_tr), min(5, len(es_tr)))
print(json.dumps({
    "es_traces": len(es_tr), "es_spans": sum(es_tr.values()), "es_spans_by_service": es_svc, "es_logs": es_logs,
    "tempo_traces": len(tempo_ids), "tempo_spans": tempo_span_total, "loki_logs": loki_logs,
    "traces_in_both": len(both), "only_es": len(set(es_tr) - tempo_ids), "only_tempo": len(tempo_ids - set(es_tr)),
    "sample_es_ids_found_in_tempo": {t[:8]: tempo_spans(t) for t in sample},
}, ensure_ascii=False, indent=1))

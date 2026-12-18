"""day77 ステップ4: 期間 [start, end]（エポック秒）のトレースを、Tempo と Cloud Trace で数え、何本かの木の形を比べる
  GOOGLE_CLOUD_PROJECT=... python3 gcp_count.py <start> <end>"""
import json, os, random, subprocess, sys, time, urllib.request, urllib.parse

P = os.environ["GOOGLE_CLOUD_PROJECT"]
TEMPO = "http://127.0.0.1:3200"
start, end = int(sys.argv[1]), int(sys.argv[2])
TOKEN = os.environ["GCP_TOKEN"]  # GCP_TOKEN=$(gcloud auth print-access-token) で渡す（表示しない）


def get(url, auth=False):
    h = {"Authorization": f"Bearer {TOKEN}"} if auth else {}
    with urllib.request.urlopen(urllib.request.Request(url, headers=h), timeout=60) as r:
        return json.load(r)


def rfc(t):
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t))


# Cloud Trace: 一覧を COMPLETE で（スパンごと）めくる
ct = {}
tok = ""
while True:
    q = {"startTime": rfc(start - 5), "endTime": rfc(end + 30), "pageSize": 1000, "view": "COMPLETE"}
    if tok:
        q["pageToken"] = tok
    d = get(f"https://cloudtrace.googleapis.com/v1/projects/{P}/traces?{urllib.parse.urlencode(q)}", auth=True)
    for t in d.get("traces", []):
        ct[t["traceId"]] = t["spans"]
    tok = d.get("nextPageToken")
    if not tok:
        break

q = urllib.parse.urlencode({"q": "{}", "start": start - 5, "end": end + 30, "limit": 10000})
tempo_ids = {t["traceID"].rjust(32, "0") for t in get(f"{TEMPO}/api/search?{q}").get("traces", [])}


def tempo_tree(tid):
    d = get(f"{TEMPO}/api/v2/traces/{tid}")
    spans = []
    for b in d.get("trace", {}).get("resourceSpans", []):
        svc = next((a["value"].get("stringValue") for a in b["resource"]["attributes"] if a["key"] == "service.name"), "?")
        for ss in b.get("scopeSpans", []):
            for s in ss["spans"]:
                spans.append((svc, s["name"], bool(s.get("parentSpanId"))))
    return spans


def ct_tree(spans):
    # v1 のスパン: labels に g.co/r/generic_task/job か service.name が入る
    out = []
    for s in spans:
        lb = s.get("labels", {})
        svc = lb.get("service.name") or lb.get("g.co/gae/app/module") or next((v for k, v in lb.items() if k.endswith("service.name")), "?")
        out.append((svc, s["name"], "parentSpanId" in s))
    return out


tempo_span_total = 0
for t in tempo_ids:
    tempo_span_total += len(tempo_tree(t))
both = sorted(set(ct) & tempo_ids)
cmp = []
for t in random.sample(both, min(5, len(both))):
    a, b = sorted(tempo_tree(t)), sorted(ct_tree(ct[t]))
    cmp.append({"trace": t[:8], "tempo_spans": len(a), "ct_spans": len(b),
                "tempo_svc": sorted({x[0] for x in a}), "ct_svc": sorted({x[0] for x in b}),
                "tempo_roots": sum(1 for x in a if not x[2]), "ct_roots": sum(1 for x in b if not x[2]),
                "same_names": sorted(x[1] for x in a) == sorted(x[1] for x in b)})
sample_labels = sorted(ct[both[0]][0].get("labels", {}).keys()) if both else []
print(json.dumps({"ct_traces": len(ct), "ct_spans": sum(len(v) for v in ct.values()),
                  "tempo_traces": len(tempo_ids), "tempo_spans": tempo_span_total,
                  "in_both": len(both), "only_ct": len(set(ct) - tempo_ids), "only_tempo": len(tempo_ids - set(ct)),
                  "compare": cmp, "ct_label_keys_example": sample_labels}, ensure_ascii=False, indent=1))

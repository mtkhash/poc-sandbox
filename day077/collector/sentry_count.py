"""day77 ステップ3: Sentry の API で、Issue・トレース・ログを数える。
トークンは環境変数 SENTRY_AUTH_TOKEN から読む（compose.sentry.yaml の sentry-count が day077/.env を env_file で渡す）。
権限は org:read・project:read・event:read。出力では 10 桁以上の数字（組織・プロジェクトの ID）を <id> に伏せる
  docker compose ... --profile count run --rm sentry-count [trace_id ...]
"""
import json, os, re, sys, urllib.parse, urllib.request, urllib.error

ORG = os.environ.get("SENTRY_ORG", "mtkhash")
PROJ = os.environ.get("SENTRY_PROJECT", "sns")
TOKEN = os.environ["SENTRY_AUTH_TOKEN"]
BASE = "https://sentry.io/api/0"
PERIOD = os.environ.get("PERIOD", "48h")


HIDE = {TOKEN: "<token>"}  # 組織・プロジェクトの数字の ID も、分かったら足す（trace_id の中の数字の並びは伏せない）


def scrub(s):
    s = str(s)
    for k, v in HIDE.items():
        s = s.replace(k, v)
    return s


def out(*a):
    print(*(scrub(x) for x in a))


def get(path, **q):
    url = f"{BASE}{path}"
    if q:
        url += "?" + urllib.parse.urlencode(q, doseq=True)
    req = urllib.request.Request(url, headers={"Authorization": f"Bearer {TOKEN}"})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return json.load(r)
    except urllib.error.HTTPError as e:
        out(f"  HTTP {e.code} {path} {e.read()[:300]!r}")
        return None


# プロジェクト（slug の確かめと、events の API に渡す数字の ID。ID は表に出さない）
projs = get(f"/organizations/{ORG}/projects/") or []
out("projects:", [p["slug"] for p in projs])
pid = next(p["id"] for p in projs if p["slug"] == PROJ)
HIDE[pid] = "<プロジェクトID>"
HIDE[(get(f"/organizations/{ORG}/") or {}).get("id", TOKEN)] = "<組織ID>"
# Tempo の検索は trace_id の先頭の 0 を落とすので、32 桁にそろえる
TIDS = [t.rjust(32, "0") for t in sys.argv[1:]]

# 1. Issue（状態を問わず全部）
issues = get(f"/projects/{ORG}/{PROJ}/issues/", statsPeriod="14d", query="")  # issues の statsPeriod は ''・24h・14d だけ or []
out(f"== issues: {len(issues)}")
for i in issues:
    out(" ", i["shortId"], "|", i["title"], "| count", i["count"], "| type", i.get("issueType") or i.get("type"),
        "| category", i.get("issueCategory"), "| level", i.get("level"), "| culprit", i.get("culprit"),
        "| firstSeen", i["firstSeen"], "| platform", i.get("platform"))
    ev = get(f"/organizations/{ORG}/issues/{i['id']}/events/latest/")
    if ev:
        tags = {t["key"]: t["value"] for t in ev.get("tags", [])}
        tr = (ev.get("contexts") or {}).get("trace") or {}
        out("    latest event: type", ev.get("type"), "| trace", tr.get("trace_id"), "| span", tr.get("span_id"),
            "| op", tr.get("op"), "| tags", {k: v for k, v in tags.items() if k in ("service", "service.name", "transaction", "level", "environment", "otel.kind")})
        exc = [e for e in ev.get("entries", []) if e.get("type") == "exception"]
        if exc:
            for v in exc[0]["data"]["values"]:
                frames = (v.get("stacktrace") or {}).get("frames") or []
                out("    exception:", v.get("type"), "|", (v.get("value") or "")[:120], "| frames", len(frames))


def events(dataset, fields, query, limit=100):
    return get(f"/organizations/{ORG}/events/", dataset=dataset, field=fields, query=query,
               project=pid, statsPeriod=PERIOD, per_page=limit)


# エラーのイベント（SDK が送る例外。Issue の元）の数
r = events("errors", ["count()"], "")
out("== error events (dataset=errors):", r and r.get("data"))


# 2. トレース（spans の dataset を trace で絞る）
for tid in TIDS:
    r = events("spans", ["project", "span.op", "span.description", "span.status", "transaction", "is_transaction", "trace"],
               f"trace:{tid}")
    if r is None:
        continue
    rows = r.get("data", [])
    by = {}
    for x in rows:
        by[x.get("project")] = by.get(x.get("project"), 0) + 1
    status = sorted({x.get("span.status") for x in rows if x.get("span.status") not in (None, "", "ok")}, key=str)
    out(f"== trace {tid}: spans {len(rows)} | by project {by} | transactions {sum(1 for x in rows if x.get('is_transaction'))} | non-ok status {status}")
    for x in rows:
        if x.get("span.status") not in (None, "", "ok") or x.get("is_transaction"):
            out("   ", x.get("is_transaction") and "T" or " ", x.get("span.op"), "|", (x.get("span.description") or "")[:70],
                "| status", x.get("span.status"), "| transaction", x.get("transaction"))

# 3. ログ
for q in ["", "severity:error"] + [f"trace:{t}" for t in TIDS]:
    r = events("ourlogs", ["timestamp", "severity", "message", "trace", "service"], q, limit=100)
    if r is None:
        continue
    rows = r.get("data", [])
    out(f"== logs query={q!r}: {len(rows)}")
    cnt = {}
    for x in rows:
        k = (x.get("severity"), (x.get("message") or "")[:40], x.get("service"))
        cnt[k] = cnt.get(k, 0) + 1
    for k, v in sorted(cnt.items(), key=lambda kv: -kv[1]):
        tids = {x.get("trace") for x in rows if (x.get("severity"), (x.get("message") or "")[:40], x.get("service")) == k}
        out("   ", v, k, "| distinct trace", len(tids), "| e.g.", sorted(tids, key=str)[:2])

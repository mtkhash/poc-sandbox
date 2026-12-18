"""day77 ステップ4: 1リクエストに自分で traceparent を付けて送り、その trace_id が見つかるまでの秒数を測る
  GOOGLE_CLOUD_PROJECT=... python3 gcp_latency.py <回数> [Cookie]
見る所: Tempo の検索（/api/search の TraceQL）・Tempo を ID で引く・Cloud Trace を ID で引く（v1 traces/<id>）・
Cloud Trace の一覧（v1 traces?filter）・Cloud Logging（entries:list で trace の欄）。
アクセストークンは gcloud auth print-access-token（ユーザーの資格情報。表示しない）"""
import json, os, secrets, subprocess, sys, time, urllib.request, urllib.parse

P = os.environ["GOOGLE_CLOUD_PROJECT"]
# web（Next.js）は外からの traceparent を使わない（day26 ステップ5）ので、受け取る Go に送る
WEB = os.environ.get("TARGET", "http://localhost:8101/me")
TEMPO = "http://127.0.0.1:3200"
N = int(sys.argv[1]) if len(sys.argv) > 1 else 5
COOKIE = sys.argv[2] if len(sys.argv) > 2 else ""
TOKEN = os.environ["GCP_TOKEN"]  # GCP_TOKEN=$(gcloud auth print-access-token) で渡す（表示しない）


def get(url, body=None, auth=False):
    h = {"Content-Type": "application/json"}
    if auth:
        h["Authorization"] = f"Bearer {TOKEN}"
    req = urllib.request.Request(url, data=json.dumps(body).encode() if body else None, headers=h)
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        return e.code, {}


def rfc(t):
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t))


def found(kind, tid, t0):
    if kind == "tempo_search":
        q = urllib.parse.urlencode({"q": f'{{ trace:id = "{tid}" }}', "start": int(t0) - 60, "end": int(time.time()) + 60})
        s, d = get(f"{TEMPO}/api/search?{q}")
        return bool(d.get("traces"))
    if kind == "tempo_id":
        s, d = get(f"{TEMPO}/api/v2/traces/{tid}")
        return s == 200 and bool(d.get("trace"))
    if kind == "ct_id":
        s, d = get(f"https://cloudtrace.googleapis.com/v1/projects/{P}/traces/{tid}", auth=True)
        return s == 200 and bool(d.get("spans"))
    if kind == "ct_list":
        q = urllib.parse.urlencode({"startTime": rfc(t0 - 60), "endTime": rfc(time.time() + 60), "pageSize": 1000, "view": "MINIMAL"})
        s, d = get(f"https://cloudtrace.googleapis.com/v1/projects/{P}/traces?{q}", auth=True)
        return any(t["traceId"] == tid for t in d.get("traces", []))
    if kind == "logging":
        body = {"resourceNames": [f"projects/{P}"], "pageSize": 5,
                "filter": f'trace="projects/{P}/traces/{tid}" AND timestamp>="{rfc(t0 - 60)}"'}
        s, d = get("https://logging.googleapis.com/v2/entries:list", body, auth=True)
        return bool(d.get("entries"))


KINDS = os.environ.get("KINDS", "tempo_search,tempo_id,ct_id,ct_list,logging").split(",")
rows = []
for i in range(N):
    tid = secrets.token_hex(16)
    t0 = time.time()
    # /me の失敗のログがほしい時は COOKIE なしで送る（identify のログ）。ここでは画面を開く
    req = urllib.request.Request(WEB, headers={"traceparent": f"00-{tid}-{secrets.token_hex(8)}-01", "Cookie": COOKIE})
    try:
        urllib.request.urlopen(req, timeout=20).read()
    except urllib.error.HTTPError:
        pass
    got = {}
    while len(got) < len(KINDS) and time.time() - t0 < 180:
        for k in KINDS:
            if k not in got and found(k, tid, t0):
                got[k] = round(time.time() - t0, 1)
        time.sleep(0.5)
    rows.append({"trace": tid[:8], **{k: got.get(k, "180+") for k in KINDS}})
    print(json.dumps(rows[-1]), flush=True)

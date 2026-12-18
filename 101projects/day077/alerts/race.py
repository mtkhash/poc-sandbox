"""day77 ステップ5: DB を止めて Go の ERROR のログを出し続け、3つの道具のアラートが発火になるまでの秒数を測る
  GOOGLE_CLOUD_PROJECT=... GCP_TOKEN=$(gcloud auth print-access-token) KIBANA_RULE=<id> python3 race.py
- ERROR のログ: DB を止めた間に、Go の GET /me（Bearer）を 2 秒ごとに呼ぶ（identify が ERROR を書く。ステップ3・4）
- 見る所（2 秒ごと）: Grafana の /api/prometheus/grafana/api/v1/alerts、Kibana のルールの execution_status、
  Cloud Monitoring の alerts.list（v3）
- 時刻の起点は、最初に 500 が返った時刻（そのリクエストの ERROR のログが書かれた時刻とほぼ同じ）"""
import json, os, subprocess, time, urllib.request
from datetime import datetime

P = os.environ.get("GOOGLE_CLOUD_PROJECT", "")
GT = os.environ.get("GCP_TOKEN", "")  # 表示しない。gcp を測らない時は要らない
KR = os.environ["KIBANA_RULE"]
LIMIT = int(os.environ.get("LIMIT", "420"))
# 測る道具（Cloud Monitoring は開いた発火が自動で閉じるまで 30 分、次が開かないので、繰り返す時は外す）
TOOLS = os.environ.get("TOOLS", "grafana,kibana,gcp").split(",")


def req(url, data=None, headers=None, method=None):
    r = urllib.request.Request(url, data=data, headers=headers or {}, method=method)
    try:
        with urllib.request.urlopen(r, timeout=10) as res:
            return res.status, json.load(res)
    except urllib.error.HTTPError as e:
        return e.code, {}


def iso(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()


_, tok = req("http://localhost:8101/tokens", json.dumps({"name": "day77load", "password": "day77-load-password-xyz"}).encode(),
             {"Content-Type": "application/json"})
bearer = {"Authorization": "Bearer " + tok["accessToken"]}


def grafana():
    _, d = req("http://localhost:3000/api/prometheus/grafana/api/v1/alerts")
    for a in d.get("data", {}).get("alerts", []):
        if a["state"].startswith("Alerting"):
            return iso(a["activeAt"])
    return None


def kibana():
    _, d = req(f"http://localhost:5677/api/alerting/rule/{KR}")
    st = d.get("execution_status", {})
    if st.get("status") == "active":
        return iso(st["last_execution_date"])
    return None


def gcp():
    _, d = req(f"https://monitoring.googleapis.com/v3/projects/{P}/alerts?filter=" + urllib.parse.quote('state="OPEN"'),
               headers={"Authorization": "Bearer " + GT})
    for a in d.get("alerts", []):
        return iso(a["openTime"])
    return None


import urllib.parse  # noqa: E402

subprocess.run(["docker", "stop", "sns-db-1"], check=True, capture_output=True)
t_err, seen, own = None, {}, {}
t_start = time.time()
try:
    while time.time() - t_start < LIMIT and len(seen) < len(TOOLS):
        s, _ = req("http://localhost:8101/me", headers=bearer)
        if s == 500 and t_err is None:
            t_err = time.time()
        if t_err:
            for name, f in (("grafana", grafana), ("kibana", kibana), ("gcp", gcp)):
                if name in TOOLS and name not in seen:
                    v = f()
                    if v:
                        seen[name] = round(time.time() - t_err, 1)
                        own[name] = round(v - t_err, 1)
                        print(f"{name}: 見えた {seen[name]} 秒・道具の記録した発火の時刻 {own[name]} 秒", flush=True)
        time.sleep(2)
finally:
    subprocess.run(["docker", "start", "sns-db-1"], check=True, capture_output=True)
print(json.dumps({"first_500": t_err and datetime.fromtimestamp(t_err).isoformat(), "seen_s": seen, "own_s": own,
                  "not_fired": [n for n in TOOLS if n not in seen]}, ensure_ascii=False))

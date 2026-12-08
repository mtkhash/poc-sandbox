#!/usr/bin/env python3
"""day74 ステップ1: 判定1回の手間（X-Flag-Eval-Us）と /timeline の応答の時間を、api（8101）に直に 300 回ずつ。
  python3 step1_eval.py <ラベル>"""
import http.client, json, statistics, sys, time
sys.path.insert(0, ".")
from step1 import login
tok = login()
ev, ms = [], []
for i in range(300):
    c = http.client.HTTPConnection("127.0.0.1", 8101, timeout=5)
    t = time.perf_counter()
    c.request("GET", "/timeline", headers={"Authorization": "Bearer " + tok})
    r = c.getresponse(); r.read()
    ms.append((time.perf_counter() - t) * 1000)
    ev.append(int(r.getheader("X-Flag-Eval-Us")))
    c.close()
q = lambda a, p: sorted(a)[int(len(a) * p)]
print(json.dumps({"label": sys.argv[1], "eval_us_first5": ev[:5], "eval_us_p50": q(ev, .5), "eval_us_p99": q(ev, .99), "eval_us_max": max(ev),
                  "timeline_ms_p50": round(q(ms, .5), 2), "timeline_ms_p99": round(q(ms, .99), 2)}))

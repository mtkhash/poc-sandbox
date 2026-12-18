#!/usr/bin/env python3
"""day74 ステップ6: 正しい順で timeline_v2 を片付ける間、lb 越しの失敗と v1 を数える。

1. flags.json を100% on  2.（前もって）v1 の道を消したイメージを作っておく  3. api → 12秒待つ → api2 を作り直す  4. flags.json から消す
lb（:8103）に GET /timeline を 20ms おきに送り、logs/step6.jsonl に書く。FLAGD_HOST=flagd で起動しておく。
"""
import json
import os
import subprocess
import threading
import time

from step1 import FLAGS, HERE, SNS, call, login

rows, stop = [], threading.Event()
T0 = time.monotonic()
ENV = dict(os.environ, FLAGD_HOST="flagd")


def now():
    return time.monotonic() - T0


def sampler(token):
    while not stop.is_set():
        t = now()
        try:
            r, _ = call("GET", "/timeline", token=token)
            rows.append({"t": round(t, 3), "status": r.status, "variant": r.getheader("X-Timeline-Variant"),
                         "inst": r.getheader("X-Instance"), "ms": round((now() - t) * 1000, 1)})
        except Exception as e:  # noqa: BLE001
            rows.append({"t": round(t, 3), "status": "err", "err": str(e)[:80], "ms": round((now() - t) * 1000, 1)})
        time.sleep(0.02)


def mark(name):
    rows.append({"t": round(now(), 3), "event": name})
    print(f"{now():7.2f}s {name}", flush=True)


def recreate(svc):
    subprocess.run(["docker", "compose", "--profile", "lb", "--profile", "flags", "up", "-d", "--no-deps", svc],
                   cwd=SNS, env=ENV, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def main():
    doc = json.loads(FLAGS.read_text())
    doc["flags"]["timeline_v2"]["defaultVariant"] = "on"
    FLAGS.write_text(json.dumps(doc, indent=2) + "\n")
    time.sleep(3)
    th = threading.Thread(target=sampler, args=(login(),), daemon=True)
    th.start()
    try:
        time.sleep(3)
        mark("api を作り直す")
        recreate("api")
        mark("api の作り直しが終わった")
        time.sleep(12)  # lb が api を戻すまで（fail_timeout 10s）
        mark("api2 を作り直す")
        recreate("api2")
        mark("api2 の作り直しが終わった")
        time.sleep(12)
        mark("flags.json から消す")
        del doc["flags"]["timeline_v2"]
        FLAGS.write_text(json.dumps(doc, indent=2) + "\n")
        time.sleep(5)
    finally:
        stop.set()
        th.join()
    (HERE / "logs/step6.jsonl").write_text("".join(json.dumps(r) + "\n" for r in rows))
    seg, cur = {}, "100% on"
    for r in rows:
        if "event" in r:
            cur = r["event"]
            continue
        s = seg.setdefault(cur, {"n": 0, "kinds": {}, "ms": []})
        s["n"] += 1
        k = f'{r["status"]} {r.get("variant")} {(r.get("inst") or "")[:6]}'
        s["kinds"][k] = s["kinds"].get(k, 0) + 1
        s["ms"].append(r["ms"])
    for name, s in seg.items():
        ms = sorted(s["ms"])
        print(f"== {name}: n={s['n']} p50={ms[len(ms)//2]}ms max={ms[-1]}ms {s['kinds']}")


if __name__ == "__main__":
    main()

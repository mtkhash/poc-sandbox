#!/usr/bin/env python3
"""day74 ステップ5: フラグが使えない時。v2 を100%にして、(1) flagd を止める・起こす、(2) flags.json から timeline_v2 を消す。

lb（:8103）に GET /timeline を 20ms おきに送り、X-Timeline-Variant・X-Flag-Reason・応答時間を logs/step5.jsonl に書く。
FLAGD_HOST=flagd で起動しておく。終わったら flags.json を元に戻す。
"""
import json
import subprocess
import threading
import os
import time

from step1 import FLAGS, HERE, SNS, call, login

STOP_FOR = float(os.environ.get("STOP_FOR", "15"))  # flagd を止めておく秒
rows, stop = [], threading.Event()
T0 = time.monotonic()


def now():
    return time.monotonic() - T0


def sampler(token):
    while not stop.is_set():
        t = now()
        try:
            r, _ = call("GET", "/timeline", token=token)
            rows.append({"t": round(t, 3), "status": r.status, "variant": r.getheader("X-Timeline-Variant"),
                         "reason": r.getheader("X-Flag-Reason"), "ms": round((now() - t) * 1000, 1)})
        except Exception as e:  # noqa: BLE001
            rows.append({"t": round(t, 3), "status": "err", "err": str(e)[:80], "ms": round((now() - t) * 1000, 1)})
        time.sleep(0.02)


def mark(name):
    rows.append({"t": round(now(), 3), "event": name})
    print(f"{now():7.2f}s {name}", flush=True)


def compose(*args):
    subprocess.run(["docker", "compose", "--profile", "lb", "--profile", "flags", *args], cwd=SNS, check=True,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def main():
    original = FLAGS.read_text()
    doc = json.loads(original)
    doc["flags"]["timeline_v2"]["defaultVariant"] = "on"
    FLAGS.write_text(json.dumps(doc, indent=2) + "\n")
    time.sleep(3)
    token = login()
    th = threading.Thread(target=sampler, args=(token,), daemon=True)
    th.start()
    try:
        time.sleep(3)
        mark("flagd stop")
        compose("stop", "flagd")
        mark("flagd stopped")
        time.sleep(STOP_FOR)
        mark("flagd start")
        compose("start", "flagd")
        mark("flagd started")
        time.sleep(15)
        mark("remove timeline_v2")
        del doc["flags"]["timeline_v2"]
        FLAGS.write_text(json.dumps(doc, indent=2) + "\n")
        time.sleep(6)
        mark("restore")
        FLAGS.write_text(original)
        time.sleep(3)
    finally:
        stop.set()
        th.join()
        FLAGS.write_text(original)
    (HERE / f"logs/step5-stop{STOP_FOR:g}.jsonl").write_text("".join(json.dumps(r) + "\n" for r in rows))
    # 区間ごとにまとめる
    seg, cur = {}, "100% on"
    for r in rows:
        if "event" in r:
            cur = r["event"]
            continue
        s = seg.setdefault(cur, {"n": 0, "kinds": {}, "ms": []})
        s["n"] += 1
        k = f'{r["status"]} {r.get("variant")} {r.get("reason")}'
        if k not in s["kinds"]:
            s["kinds"][k] = {"n": 0, "first": r["t"], "last": r["t"]}
        s["kinds"][k]["n"] += 1
        s["kinds"][k]["last"] = r["t"]
        s["ms"].append(r["ms"])
    for name, s in seg.items():
        ms = sorted(s["ms"])
        print(f"== {name}: n={s['n']} p50={ms[len(ms)//2]}ms max={ms[-1]}ms")
        for k, v in s["kinds"].items():
            print(f"   {k}: {v['n']} ({v['first']}〜{v['last']}s)")


if __name__ == "__main__":
    main()

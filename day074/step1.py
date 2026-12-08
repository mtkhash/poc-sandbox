#!/usr/bin/env python3
"""day74 ステップ1: フラグを切り替えてから、lb 越しの応答が全部 v2 になるまでの時間と失敗を測る。

  python3 step1.py A 1   # 環境変数 TIMELINE_V2=1 を付けて api・api2 を作り直す（FLAGD_HOST なしで起動しておく）
  python3 step1.py B 1   # flagd の flags.json の defaultVariant を off → on に書き換える（FLAGD_HOST=flagd で起動しておく）

lb（127.0.0.1:8103）に GET /timeline を 20ms おきに（毎回新しい接続で）送り、時刻・状態・X-Timeline-Variant・X-Instance を
logs/step1-<方式>-<回>.jsonl に書く。切り替えの前に 3 秒、全部が v2 になってから 5 秒は送り続ける。終わったら off に戻す。
"""
import http.client
import json
import os
import pathlib
import subprocess
import sys
import threading
import time

HERE = pathlib.Path(__file__).resolve().parent
SNS = HERE.parent / "products" / "sns"
FLAGS = SNS / "flags" / "flags.json"
LB = ("127.0.0.1", 8103)
NAME, PW = "flag74a", "flag74-password-river-stone"


def call(method, path, body=None, token=None, timeout=5):
    c = http.client.HTTPConnection(*LB, timeout=timeout)
    h = {"Content-Type": "application/json"}
    if token:
        h["Authorization"] = "Bearer " + token
    c.request(method, path, body=json.dumps(body) if body else None, headers=h)
    r = c.getresponse()
    data = r.read()
    c.close()
    return r, data


def login():
    r, _ = call("POST", "/users", {"name": NAME, "password": PW, "displayName": NAME})
    if r.status not in (201, 409):
        raise SystemExit(f"登録 {r.status}")
    r, data = call("POST", "/tokens", {"name": NAME, "password": PW})
    if r.status != 200:
        raise SystemExit(f"ログイン {r.status} {data[:200]}")
    return json.loads(data)["accessToken"]


def compose(env, *args):
    e = dict(os.environ, **env)
    subprocess.run(["docker", "compose", "--profile", "lb", "--profile", "flags", *args], cwd=SNS, env=e, check=True,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def set_flag(variant):
    d = json.loads(FLAGS.read_text())
    d["flags"]["timeline_v2"]["defaultVariant"] = variant
    FLAGS.write_text(json.dumps(d, indent=2, ensure_ascii=False) + "\n")


def main():
    mode, rnd = sys.argv[1], sys.argv[2]
    token = login()
    rows, stop = [], threading.Event()
    t0 = time.time()

    def probe():
        while not stop.is_set():
            ts = time.time()
            row = {"t": round(ts - t0, 3)}
            try:
                r, _ = call("GET", "/timeline", token=token, timeout=10)
                row.update(status=r.status, variant=r.getheader("X-Timeline-Variant"), inst=r.getheader("X-Instance"))
            except Exception as ex:  # つながらない・切られた
                row.update(status="err", err=type(ex).__name__)
            row["ms"] = round((time.time() - ts) * 1000, 1)
            rows.append(row)
            time.sleep(max(0, 0.02 - (time.time() - ts)))

    th = threading.Thread(target=probe)
    th.start()
    time.sleep(3)
    t_switch = time.time() - t0
    if mode == "A":
        compose({"TIMELINE_V2": "1", "FLAGD_HOST": ""}, "up", "-d", "api", "api2")
    else:
        set_flag("on")
    t_cmd_done = time.time() - t0
    # 全部が v2 になってから 5 秒、または 90 秒まで
    deadline = time.time() + 90
    while time.time() < deadline:
        recent = [r for r in rows if r["t"] > time.time() - t0 - 5]
        if recent and all(r.get("variant") == "v2" for r in recent) and time.time() - t0 - t_switch > 5:
            break
        time.sleep(0.2)
    stop.set()
    th.join()

    after = [r for r in rows if r["t"] >= t_switch]
    # 全部 v2 になった時刻 = 最後の「v2 でない応答」の次
    last_bad = max((r["t"] for r in after if r.get("variant") != "v2"), default=t_switch)
    last_v1 = max((r["t"] for r in after if r.get("variant") == "v1"), default=None)
    fails = [r for r in after if r["status"] != 200]
    kinds = {}
    for r in fails:
        k = str(r["status"]) + ("/" + r["err"] if "err" in r else "")
        kinds[k] = kinds.get(k, 0) + 1
    first_v2 = {}
    for r in after:
        if r.get("variant") == "v2" and r["inst"] not in first_v2:
            first_v2[r["inst"]] = round(r["t"] - t_switch, 3)
    out = HERE / "logs"
    out.mkdir(exist_ok=True)
    with open(out / f"step1-{mode}-{rnd}.jsonl", "w") as f:
        for r in rows:
            f.write(json.dumps(r) + "\n")
    summary = {
        "mode": mode, "round": rnd,
        "cmd_s": round(t_cmd_done - t_switch, 3),
        "all_v2_s": round(last_bad - t_switch, 3),
        "last_v1_s": None if last_v1 is None else round(last_v1 - t_switch, 3),
        "reqs_after": len(after), "fails": len(fails), "fail_kinds": kinds,
        "first_fail_s": round(fails[0]["t"] - t_switch, 3) if fails else None,
        "last_fail_s": round(fails[-1]["t"] - t_switch, 3) if fails else None,
        "first_v2_per_instance_s": first_v2,
        "max_ms": max(r["ms"] for r in after),
    }
    print(json.dumps(summary, ensure_ascii=False))
    with open(out / "step1-summary.jsonl", "a") as f:
        f.write(json.dumps(summary, ensure_ascii=False) + "\n")

    # 戻す（計測の外）
    if mode == "A":
        compose({"TIMELINE_V2": "", "FLAGD_HOST": ""}, "up", "-d", "api", "api2")
    else:
        set_flag("off")
    time.sleep(5)


if __name__ == "__main__":
    main()

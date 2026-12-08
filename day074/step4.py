#!/usr/bin/env python3
"""day74 ステップ4: 壊れた新機能（v2 の道がフォロー0人で 500。LAB_V2_BUG=1）を見つけて、戻す。

  python3 step4.py setup              # 300人を作る（f74u000〜089 はフォローなし、090〜299 は f74u000 をフォロー）
  python3 step4.py detect-flag 30     # flagd で timeline_v2 を 10%。全体の 5xx と v2 の 5xx が有意になる要求の番号（30回）
  python3 step4.py detect-canary 30   # LB_CONF=canary-weight.conf・API2_VERSION=canary で起動しておく。全体と X-Version=canary
  python3 step4.py rollback-flag 1    # ① flags.json で off（timeline_v2 を 10% にして待つ → off）
  python3 step4.py rollback-lb 1      # ② canary-weight.conf の api2 を down にして nginx -s reload
  python3 step4.py rollback-deploy 1  # ③ api2 を前の版（API2_VERSION なし）で作り直す

各回の100人は、フォローなし90人から30人・フォローあり210人から70人を選ぶ（flagd の 10% に入る人はハッシュで決まっているので、
人の組を替えて v2 に入る人を変える）。100人を順に1周ずつ GET /timeline（lb 越し、つなぎっぱなし）。
各回 100人 × 20周 = 2000要求を送り、要求ごとの 5xx の並びから、2つの判定で「初めて壊れていると言えた」全体の要求の通し番号を出す:
  naive … 帰無仮説「5xx の率 0.005」の片側の二項検定を、毎要求ごとに見て p<0.01 になった所（覗き見。何度も検定するので誤報が増える）
  sprt  … 逐次の確率比（0.005 対 0.025）を 0 で下止めして足し、ln(99) を越えた所（CUSUM の形）
第3引数に名前を付けると、ログの名前を変える（不具合を仕込まない A/A は LAB_V2_BUG なしで起動して aa-flag など）。
v2 の 5xx は「その人の版」で数える（実験用の 503 は判定の前に返るので X-Timeline-Variant が付かない。人の版は別の応答で覚える）。
"""
import http.client
import json
import math
import os
import pathlib
import random
import subprocess
import sys
import threading
import time

HERE = pathlib.Path(__file__).resolve().parent
SNS = HERE.parent / "products" / "sns"
FLAGS = SNS / "flags" / "flags.json"
CANARY_CONF = SNS / "lb" / "canary-weight.conf"
LOGS = HERE / "logs"
LB = ("127.0.0.1", 8103)
PW = "step4-password-river-stone74"
NOFOLLOW = [f"f74u{i:03d}" for i in range(90)]
FOLLOW = [f"f74u{i:03d}" for i in range(90, 300)]
BASE, ALPHA = 0.005, 0.01
conn = http.client.HTTPConnection(*LB, timeout=10)
tokens = {}  # 名前 → (トークン, 取った時刻)


def call(method, path, body=None, token=None, c=None):
    c = c or conn
    h = {"Content-Type": "application/json"}
    if token:
        h["Authorization"] = "Bearer " + token
    c.request(method, path, body=json.dumps(body) if body else None, headers=h)
    r = c.getresponse()
    return r, r.read()


def retry(fn):
    """実験用の 503 に当たったら送り直す（登録・ログイン・フォロー）"""
    for _ in range(20):
        r, data = fn()
        if r.status < 500:
            return r, data
    raise SystemExit(f"5xx が続く {r.status}")


def token(name):
    t = tokens.get(name)
    if t and time.time() - t[1] < 240:  # ACCESS_TTL は5分
        return t[0]
    r, data = retry(lambda: call("POST", "/tokens", {"name": name, "password": PW}))
    if r.status != 200:
        raise SystemExit(f"ログイン {name} {r.status} {data[:200]}")
    tokens[name] = (json.loads(data)["accessToken"], time.time())
    return tokens[name][0]


def setup():
    for n in NOFOLLOW + FOLLOW:
        r, _ = retry(lambda: call("POST", "/users", {"name": n, "password": PW, "displayName": n}))
        if r.status not in (201, 409):
            raise SystemExit(f"登録 {n} {r.status}")
    for n in FOLLOW:
        r, _ = retry(lambda: call("PUT", f"/users/{NOFOLLOW[0]}/follow", token=token(n)))
        if r.status != 200:
            raise SystemExit(f"フォロー {n} {r.status}")
    print("setup ok")


def frac10(on):
    d = {"$schema": "https://flagd.dev/schema/v0/flags.json", "flags": {"timeline_v2": {
        "state": "ENABLED", "variants": {"on": True, "off": False}, "defaultVariant": "off"}}}
    if on:
        d["flags"]["timeline_v2"]["targeting"] = {"fractional": [["on", 10], ["off", 90]]}
    FLAGS.write_text(json.dumps(d, indent=2) + "\n")


def sf(n, k):
    """P(X >= k), X ~ Bin(n, BASE)"""
    if k <= 0:
        return 1.0
    cdf = 0.0
    for i in range(k):
        cdf += math.exp(math.lgamma(n + 1) - math.lgamma(i + 1) - math.lgamma(n - i + 1)
                        + i * math.log(BASE) + (n - i) * math.log1p(-BASE))
    return max(0.0, 1.0 - cdf)


def get_timeline(name):
    r, _ = call("GET", "/timeline", token=token(name))
    return r.status, r.getheader("X-Timeline-Variant"), r.getheader("X-Version")


P1 = 0.025                      # 逐次の検定の対立仮説（ふだんの5倍）
LLR_BAD = math.log(P1 / BASE)
LLR_OK = math.log((1 - P1) / (1 - BASE))
SPRT_UP = math.log((1 - ALPHA) / ALPHA)  # 0.99/0.01 → 4.6


def first_naive(seq):
    """毎要求ごとに片側の二項検定（覗き見）。初めて p<0.01 になった番号"""
    n = k = 0
    for i, bad in seq:
        n += 1
        k += bad
        if bad and sf(n, k) < ALPHA:
            return {"req": i, "n": n, "k": k}
    return None


def first_sprt(seq):
    """逐次の確率比検定を、下に張り付かないよう 0 で止める形（CUSUM）。上の境界を越えた番号"""
    llr, n, k = 0.0, 0, 0
    for i, bad in seq:
        n += 1
        k += bad
        llr = max(0.0, llr + (LLR_BAD if bad else LLR_OK))
        if llr >= SPRT_UP:
            return {"req": i, "n": n, "k": k}
    return None


def detect(mode, trials, label, rounds=20):
    """mode: flag（版は人ごとの X-Timeline-Variant）・canary（版は応答の X-Version）。各回 100人 × rounds 周"""
    results = []
    known = {}  # 人 → v1/v2（flag の時）
    for t in range(trials):
        rng = random.Random(t)
        users = rng.sample(NOFOLLOW, 30) + rng.sample(FOLLOW, 70)
        rng.shuffle(users)
        for u in users:
            token(u)
        seq_all, seq_sl = [], []
        i = 0
        for _ in range(rounds):
            for u in users:
                i += 1
                st, var, ver = get_timeline(u)
                if var:
                    known[u] = var
                bad = int(st >= 500)
                seq_all.append((i, bad))
                if (known.get(u) == "v2") if mode == "flag" else (ver == "canary"):
                    seq_sl.append((i, bad))
        v2users = [u for u in users if known.get(u) == "v2"] if mode == "flag" else []
        res = {"trial": t, "requests": i,
               "naive_all": first_naive(seq_all), "naive_slice": first_naive(seq_sl),
               "sprt_all": first_sprt(seq_all), "sprt_slice": first_sprt(seq_sl),
               "v2_users": len(v2users), "v2_nofollow": sum(u in NOFOLLOW for u in v2users),
               "slice_req": len(seq_sl),
               "total_5xx_rate": round(sum(b for _, b in seq_all) / len(seq_all), 4),
               "slice_5xx_rate": round(sum(b for _, b in seq_sl) / len(seq_sl), 4) if seq_sl else None}
        print(json.dumps(res), flush=True)
        results.append(res)
    (LOGS / f"step4-detect-{label}.jsonl").write_text("".join(json.dumps(r) + "\n" for r in results))


# ---- 戻す ----

def compose(env, *args):
    e = dict(os.environ, FLAGD_HOST="flagd", LAB_V2_BUG="1", LAB_FAIL_RATE="0", LOGIN_IP_BURST="10000",
             LOGIN_IP_EVERY="1ms", LB_CONF="canary-weight.conf", **env)
    t0 = time.time()
    subprocess.run(["docker", "compose", "--profile", "lb", "--profile", "flags", *args], cwd=SNS, env=e, check=True,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    return time.time() - t0


def hammer(users, stop, out):
    """20ms おきに、毎回新しい接続で GET /timeline。users を順に回す"""
    i = 0
    while not stop.is_set():
        u = users[i % len(users)]
        i += 1
        t = time.time()
        try:
            c = http.client.HTTPConnection(*LB, timeout=5)
            r, _ = call("GET", "/timeline", token=token(u), c=c)
            c.close()
            out.append({"t": t, "st": r.status, "var": r.getheader("X-Timeline-Variant"), "ver": r.getheader("X-Version"), "u": u})
        except Exception as e:  # noqa: BLE001
            out.append({"t": t, "st": "err", "e": type(e).__name__, "u": u})
        time.sleep(max(0, 0.02 - (time.time() - t)))


def run_rollback(kind, n, users, op, after=6.0):
    out = []
    stop = threading.Event()
    for u in users:
        token(u)
    th = threading.Thread(target=hammer, args=(users, stop, out))
    th.start()
    time.sleep(3)
    t_op = time.time()
    op_dur = op()
    t_op_end = time.time()
    time.sleep(after)
    stop.set()
    th.join()
    bad = lambda x: x["st"] == "err" or x["st"] >= 500  # noqa: E731
    before = [x for x in out if x["t"] < t_op]
    post = [x for x in out if x["t"] >= t_op]
    post_bad = [x for x in post if bad(x)]
    res = {"kind": kind, "run": n, "op_sec": round(op_dur, 3),
           "before_req": len(before), "before_5xx": sum(bad(x) for x in before),
           "after_req": len(post), "after_5xx": len(post_bad),
           "after_5xx_kinds": sorted({str(x["st"]) for x in post_bad}),
           "last_5xx_sec": round(post_bad[-1]["t"] - t_op, 3) if post_bad else None,
           "op_end_sec": round(t_op_end - t_op, 3)}
    (LOGS / f"step4-{kind}-{n}.jsonl").write_text("".join(json.dumps(x) + "\n" for x in out))
    print(json.dumps(res), flush=True)
    with open(LOGS / "step4-rollback-summary.jsonl", "a") as f:
        f.write(json.dumps(res) + "\n")


def v2_nofollow_users():
    """10% で v2 に入る、フォローなしの人"""
    frac10(True)
    time.sleep(2.5)
    us = []
    for u in NOFOLLOW:
        for _ in range(5):
            st, var, _ = get_timeline(u)
            if var:
                break
        if var == "v2":
            us.append(u)
    return us


def main():
    cmd = sys.argv[1]
    n = int(sys.argv[2]) if len(sys.argv) > 2 else 1
    if cmd == "setup":
        setup()
    elif cmd == "detect-flag":
        frac10(True)
        time.sleep(2.5)
        detect("flag", n, sys.argv[3] if len(sys.argv) > 3 else "flag")
        frac10(False)
    elif cmd == "detect-canary":
        frac10(False)
        time.sleep(2.5)
        detect("canary", n, sys.argv[3] if len(sys.argv) > 3 else "canary")
    elif cmd == "rollback-flag":
        us = v2_nofollow_users()
        print("v2 のフォローなし", len(us), us, flush=True)
        for k in range(1, n + 1):
            frac10(True)
            time.sleep(3)

            def op():
                t = time.time()
                frac10(False)
                return time.time() - t
            run_rollback("flag", k, us, op)
    elif cmd == "rollback-lb":
        frac10(False)
        orig = CANARY_CONF.read_text()
        try:
            for k in range(1, n + 1):
                def op():
                    t = time.time()
                    # 同じファイルに上書き（bind mount はファイルの inode を見るので、置き換えではなく書き換える）
                    with open(CANARY_CONF, "r+") as f:
                        f.seek(0)
                        f.write(orig.replace("server api2:8080 weight=1;", "server api2:8080 weight=1 down;"))
                        f.truncate()
                    compose({"API2_VERSION": "canary"}, "exec", "-T", "lb", "nginx", "-s", "reload")
                    return time.time() - t
                run_rollback("lb", k, NOFOLLOW, op)
                with open(CANARY_CONF, "r+") as f:
                    f.seek(0)
                    f.write(orig)
                    f.truncate()
                compose({"API2_VERSION": "canary"}, "exec", "-T", "lb", "nginx", "-s", "reload")
                time.sleep(2)
        finally:
            CANARY_CONF.write_text(orig)
    elif cmd == "rollback-deploy":
        frac10(False)
        for k in range(1, n + 1):
            compose({"API2_VERSION": "canary"}, "up", "-d", "--no-deps", "api2")
            time.sleep(13)
            run_rollback("deploy", k, NOFOLLOW, lambda: compose({"API2_VERSION": ""}, "up", "-d", "--no-deps", "api2"), after=15)


if __name__ == "__main__":
    main()

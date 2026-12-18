#!/usr/bin/env python3
"""day74 ステップ3: カナリア。lb（127.0.0.1:8103）の振り分けを重み（9:1）と Authorization のハッシュ（1割）で比べる。

  python3 step3.py weight   # LB_CONF=canary-weight.conf で起動しておく
  python3 step3.py split    # LB_CONF=canary-split.conf で起動しておく（トークンの作り直しも3回）

100人を登録・ログインし、各人 GET /timeline を20回。並べ方は seq（1人ずつ20回）と rr（100人を1周ずつ）。
応答の X-Version（api=stable・api2=canary）を数え、logs/step3-<方式>.json に書く。
"""
import collections
import http.client
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
LB = ("127.0.0.1", 8103)
N, R = 100, 20
PW = "canary74-password-river-stone"
conn = http.client.HTTPConnection(*LB, timeout=10)


def call(method, path, body=None, token=None):
    h = {"Content-Type": "application/json"}
    if token:
        h["Authorization"] = "Bearer " + token
    conn.request(method, path, body=json.dumps(body) if body else None, headers=h)
    r = conn.getresponse()
    data = r.read()
    return r, data


def login(name):
    r, _ = call("POST", "/users", {"name": name, "password": PW, "displayName": name})
    if r.status not in (201, 409):
        raise SystemExit(f"登録 {name} {r.status}")
    r, data = call("POST", "/tokens", {"name": name, "password": PW})
    if r.status != 200:
        raise SystemExit(f"ログイン {name} {r.status} {data[:200]}")
    return json.loads(data)["accessToken"]


def version(token):
    r, _ = call("GET", "/timeline", token=token)
    if r.status != 200:
        return f"err{r.status}"
    return r.getheader("X-Version")


def summarize(seen):
    """seen: 名前 → 版の並び"""
    canary_counts = {n: v.count("canary") for n, v in seen.items()}
    total = sum(len(v) for v in seen.values())
    return {
        "both": sum(1 for v in seen.values() if len(set(v)) > 1),
        "canary_share": round(sum(canary_counts.values()) / total, 4),
        "errors": sum(1 for v in seen.values() for x in v if x.startswith("err")),
        # 各人の canary の回数 → 人数
        "dist": dict(sorted(collections.Counter(canary_counts.values()).items())),
    }


def run(tokens):
    out = {}
    seen = {n: [version(t) for _ in range(R)] for n, t in tokens.items()}
    out["seq"] = summarize(seen)
    seen = {n: [] for n in tokens}
    for _ in range(R):
        for n, t in tokens.items():
            seen[n].append(version(t))
    out["rr"] = summarize(seen)
    return out


def main():
    mode = sys.argv[1]
    names = [f"canary74u{i:03d}" for i in range(N)]
    tokens = {n: login(n) for n in names}
    out = run(tokens)
    if mode == "split":
        # 人ごとの版（1回目の値。split は同じトークンなら毎回同じ）
        before = {n: version(t) for n, t in tokens.items()}
        out["remint"] = []
        for k in range(3):
            tokens = {n: login(n) for n in names}
            after = {n: version(t) for n, t in tokens.items()}
            moves = collections.Counter(f"{before[n]}->{after[n]}" for n in names if before[n] != after[n])
            out["remint"].append({"round": k + 1, "changed": sum(moves.values()), "moves": dict(moves),
                                  "canary_users": sum(1 for v in after.values() if v == "canary")})
            before = after
        out["canary_users_initial"] = None  # run の seq の dist[20] を見る
    print(json.dumps(out, ensure_ascii=False, indent=1))
    (HERE / "logs" / f"step3-{mode}.json").write_text(json.dumps(out, ensure_ascii=False, indent=1) + "\n")


if __name__ == "__main__":
    main()

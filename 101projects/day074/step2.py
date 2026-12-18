"""day74 ステップ2: 一部の人だけに出す。flagd の fractional（ハッシュ）と乱数を比べる。

flagd（127.0.0.1:8013）に直接、1000人分の targetingKey で判定させる。
flags.json を段階ごとに書き換え、flagd が読み直す（1秒ごとの stat）のを待ってから測る。最後に元へ戻す。
"""
import http.client
import json
import random
import time
from pathlib import Path

FLAGS = Path(__file__).resolve().parent.parent / "products/sns/flags/flags.json"
USERS = [f"user-{i}" for i in range(1000)]
conn = http.client.HTTPConnection("127.0.0.1", 8013)


def resolve(kind, key, user):
    body = json.dumps({"flagKey": key, "context": {"targetingKey": user}})
    conn.request("POST", f"/flagd.evaluation.v1.Service/Resolve{kind}", body, {"content-type": "application/json"})
    return json.loads(conn.getresponse().read())


def frac(*pairs):
    return {"fractional": [[v, w] for v, w in pairs]}


def write(flags):
    doc = {"$schema": "https://flagd.dev/schema/v0/flags.json", "flags": {}}
    for key, (variants, targeting) in flags.items():
        doc["flags"][key] = {"state": "ENABLED", "variants": variants,
                             "defaultVariant": next(iter(variants)), "targeting": targeting}
    FLAGS.write_text(json.dumps(doc, indent=2) + "\n")
    time.sleep(2.5)  # 見張りは1秒ごと。余裕を見て待つ


BOOL = {"off": False, "on": True}
LAYOUT = {"off": "off", "a": "a", "b": "b"}


def on_set(key, kind="Boolean", variant="on"):
    return {u for u in USERS if resolve(kind, key, u)["variant"] == variant}


def main():
    original = FLAGS.read_text()
    out = {}
    try:
        # 1. 10%（on が先）と、別のフラグ other_10 も 10%
        write({"timeline_v2": (BOOL, frac(("on", 10), ("off", 90))),
               "other_10": (BOOL, frac(("on", 10), ("off", 90)))})
        flip_hash, first = 0, None
        for u in USERS:
            seen = {resolve("Boolean", "timeline_v2", u)["variant"] for _ in range(10)}
            flip_hash += len(seen) > 1
        p10 = on_set("timeline_v2")
        other = on_set("other_10")
        flip_rand = sum(len({random.random() < 0.1 for _ in range(10)}) > 1 for _ in USERS)
        out["p10_on"] = len(p10)
        out["flip_hash"] = flip_hash
        out["flip_random"] = flip_rand
        out["other_10_on"] = len(other)
        out["both_on"] = len(p10 & other)

        # 2. 50% に（on が先のまま）
        write({"timeline_v2": (BOOL, frac(("on", 50), ("off", 50)))})
        p50 = on_set("timeline_v2")
        out["p50_on"] = len(p50)
        out["kept_on_first"] = len(p10 & p50)

        # 3. on を後ろに置いて 10% → 50%
        write({"timeline_v2": (BOOL, frac(("off", 90), ("on", 10)))})
        q10 = on_set("timeline_v2")
        write({"timeline_v2": (BOOL, frac(("off", 50), ("on", 50)))})
        q50 = on_set("timeline_v2")
        out["last_p10_on"], out["last_p50_on"] = len(q10), len(q50)
        out["kept_on_last"] = len(q10 & q50)
        out["same_users_first_vs_last_10"] = len(p10 & q10)

        # 4. 変種が3つ（a・b・off）。a を 10→30% に広げた時、b の人は残るか
        write({"layout": (LAYOUT, frac(("a", 10), ("b", 10), ("off", 80)))})
        b1 = on_set("layout", "String", "b")
        a1 = on_set("layout", "String", "a")
        write({"layout": (LAYOUT, frac(("a", 30), ("b", 10), ("off", 60)))})
        b2 = on_set("layout", "String", "b")
        a2 = on_set("layout", "String", "a")
        out.update(three_a_before=len(a1), three_b_before=len(b1), three_a_after=len(a2),
                   three_b_after=len(b2), three_b_kept=len(b1 & b2), three_a_kept=len(a1 & a2))
    finally:
        FLAGS.write_text(original)
    print(json.dumps(out, ensure_ascii=False, indent=1))
    (Path(__file__).parent / "logs/step2.json").write_text(json.dumps(out, indent=1) + "\n")


if __name__ == "__main__":
    main()

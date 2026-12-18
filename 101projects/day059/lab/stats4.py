#!/usr/bin/env python3
# day59 ステップ4 の集計。python3 stats4.py out4/<ラベル> ...
#   (a)(b): 失敗の数・内訳・時間幅（k6 を始めてからの秒）、手順の時刻、写しの回数と時間、Go のログの SQL のエラー
#   (c)(d): ALL=1 の全要求から、1 秒ごとの件数・p50・p99・最大（開始の時刻で分ける）
import collections, json, os, re, sys


def pct(xs, p):
    xs = sorted(xs)
    return xs[min(len(xs) - 1, int(len(xs) * p))] if xs else 0


for d in sys.argv[1:]:
    times = {}
    head = ""
    for line in open(os.path.join(d, "times.txt")):
        parts = line.split()
        if parts[0].startswith("mode="):
            head = line.strip()
            continue
        times[" ".join(parts[:-1])] = int(parts[-1])
    t0 = times.get("k6_start", 0)
    print(f"== {d} {head}")
    for k, v in times.items():
        if k != "k6_start":
            print(f"   {k} {(v - t0) / 1000:.2f}")
    k6 = open(os.path.join(d, "k6.txt")).read()
    for m in re.finditer(r"(get|post)\s*:.*?(\d+) complete and (\d+) interrupted", k6):
        pass
    m = re.search(r"http_reqs\.*:\s*(\d+)", k6)
    if m:
        print(f"   http_reqs {m.group(1)}")
    reqs = []
    for line in open(os.path.join(d, "fail.log")):
        # k6 の console-output は logfmt（msg="..."）。中の JSON を取り出す
        m = re.search(r'msg="(.*)"\s*$', line)
        if m:
            try:
                reqs.append(json.loads(json.loads('"' + m.group(1) + '"')))
            except ValueError:
                pass
    fails = [r for r in reqs if (r["kind"] == "get" and r["status"] != 200) or (r["kind"] == "post" and r["status"] != 201)]
    print(f"   fail {len(fails)}")
    c = collections.Counter((r["kind"], r["status"], re.sub(r"[0-9a-f-]{36}", "<id>", (r.get("err") or ""))[:90]) for r in fails)
    for k, n in c.most_common(8):
        print(f"   {n} {k}")
    if fails:
        print(f"   fail_span {(min(r['start'] for r in fails) - t0) / 1000:.2f}..{(max(r['start'] for r in fails) - t0) / 1000:.2f}")
    sql = os.path.join(d, "sql.log")
    if os.path.exists(sql):
        s = open(sql).read()
        for m in re.finditer(r"backfill batches (\d+) total_ms ([\d.]+)", s):
            print(f"   backfill batches {m.group(1)} total_ms {m.group(2)}")
        ms = [float(x) for x in re.findall(r"batch \d+ rows \d+ ms ([\d.]+)", s)]
        if ms:
            print(f"   batch_ms min {min(ms)} med {pct(ms, 0.5)} max {max(ms)}")
        for line in s.splitlines():
            if "ERROR" in line:
                print("   sql " + line.strip())
    p = os.path.join(d, "db.log")
    if os.path.exists(p):
        errs = collections.Counter(m.group(1).strip() for m in re.finditer(r"ERROR:\s+(.*)", open(p).read()))
        for k, n in errs.most_common(6):
            print(f"   db.log {n} ERROR: {k[:120]}")
    # 1 秒ごと（全要求を記録した時だけ）
    if len(reqs) > len(fails) + 100:
        by = collections.defaultdict(list)
        for r in reqs:
            if r["kind"] == "get":
                by[(r["start"] - t0) // 1000].append(r["ms"])
        print("   sec n p50 p99 max")
        for s_ in sorted(by):
            xs = by[s_]
            print(f"   {s_} {len(xs)} {pct(xs, 0.5)} {pct(xs, 0.99)} {max(xs)}")
    for f in ("locks.txt", "alter.log"):
        p = os.path.join(d, f)
        if os.path.exists(p):
            for line in open(p):
                print(f"   {f}: {line.rstrip()}")

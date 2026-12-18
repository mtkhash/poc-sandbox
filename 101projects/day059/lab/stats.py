# day59 ステップ1: out1/<cond>-<n>/ の fail.log・times.txt・events.txt・k6.txt をまとめる
import json, collections, re, sys, glob, os
for d in sorted(sys.argv[1:]):
    tl = [l.split() for l in open(f"{d}/times.txt") if l.startswith("k6_start")]; t0 = int(tl[0][1])
    times = [l.split() for l in open(f"{d}/times.txt") if l.startswith("restart_")]
    rs = []
    for l in open(f"{d}/fail.log"):
        m = re.search(r'msg="(.*)"', l)
        if m: rs.append(json.loads(m.group(1).encode().decode("unicode_escape")))
    k6 = open(f"{d}/k6.txt").read()
    tot = {k: int(re.search(r"\{ kind:%s \}\.+: (\d+)" % k, k6).group(1)) for k in ["get", "post", "web"]}
    drop = re.search(r"dropped_iterations\.+: (\d+)", k6)
    print(f"== {d} total={tot} dropped={drop.group(1) if drop else 0} fail={len(rs)}")
    for t in times: print("  ", t[0], t[1], (int(t[2]) - t0) / 1000)
    for l in open(f"{d}/events.txt"):
        ns, act, name, ex, sig = l.split()
        print("   ev", act, name, ex, sig, (int(ns) // 1_000_000 - t0) / 1000)
    for line in open(f"{d}/restart-time.txt"):
        if line.startswith("real"): print("   restart", line.strip())
    c = collections.Counter((r["kind"], r["status"], r["code"], (r["err"] or "")[:50]) for r in rs)
    for k, v in sorted(c.items()): print("  ", v, k)
    for kind in ["get", "post", "web"]:
        ts = [r for r in rs if r["kind"] == kind]
        if ts: print(f"   {kind}: {(min(r['end']-r['ms'] for r in ts)-t0)/1000:.3f}〜{(max(r['end'] for r in ts)-t0)/1000:.3f}s")

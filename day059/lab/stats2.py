# day59 ステップ2: out2/<ラベル>/ をまとめる（stats.py の分に、Go の止めるログ・lb・SSE を足す）
import json, re, sys, subprocess, collections
for d in sorted(sys.argv[1:]):
    print(subprocess.run(["python3", "stats.py", d], capture_output=True, text=True).stdout, end="")
    print("  ", open(f"{d}/times.txt").readline().strip())
    for f in ["api.log", "api2.log"]:
        try:
            for l in open(f"{d}/{f}"):
                if any(k in l for k in ["止め始め", "待ち終え", "長い接続", "すぐ終わります"]):
                    j = json.loads(l); j.pop("level", None)
                    print("  ", f, j)
        except FileNotFoundError: pass
    try:
        lb = open(f"{d}/lb.log").read().splitlines()
        st = collections.Counter(re.search(r'" (\d{3}) upstream', l).group(1) for l in lb if ' upstream=' in l)
        retry = [l for l in lb if re.search(r'upstream=\S+, ', l)]
        errs = collections.Counter(re.sub(r'.*\d+#\d+: \*\d+ ', '', l).split(', client')[0] for l in lb if re.search(r'\[(warn|error)\]', l))
        print("   lb status", dict(st), "retried", len(retry), collections.Counter(re.search(r'"(\w+)', l).group(1) for l in retry))
        for k, v in errs.items(): print("   lb", v, k)
    except FileNotFoundError: pass
    lf = collections.Counter()
    lft = []
    for l in open(f"{d}/sse.txt"):
        if l.startswith(("SUMMARY", "miss")): print("  ", l.strip())
        if l.startswith("likefail"):
            p = l.split(); lf[(p[2], p[3])] += 1; lft.append(float(p[1]))
    if lf: print("   likefail", dict(lf), f"{min(lft):.3f}〜{max(lft):.3f}s")
    cuts = [float(re.search(r"at=([\d.]+)", l).group(1)) for l in open(f"{d}/sse.txt") if l.startswith("cut")]
    if cuts: print("   sse cuts at", sorted(collections.Counter(round(c) for c in cuts).items()))
    print()

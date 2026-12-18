# day59 ステップ3: out3/<ラベル>/ をまとめる。画面の失敗の内訳、restart・戻りの時間、docker のイベント、web の止める時のログ、edge の振り直しとエラー、SSE
#   python3 stats3.py out3/*-*
import json, re, sys, collections
for d in sorted(sys.argv[1:]):
    times = open(f"{d}/times.txt").read().splitlines()
    print("==", d, times[0])
    t0 = int(next(l.split()[1] for l in times if l.startswith("k6_start")))
    rel = lambda ms: (int(ms) - t0) / 1000
    for l in times[1:]:
        p = l.split()
        if p[0] != "k6_start": print(f"   {p[0]} {p[1]} {rel(p[2]):.3f}")
    try: print("   restart real", [l.split()[1] for l in open(f"{d}/restart-time.txt") if l.startswith("real")])
    except FileNotFoundError: pass
    for l in open(f"{d}/events.txt"):
        p = l.split()
        if "sns-web" in p[2]: print(f"   ev {p[1]} {p[2]} {p[3]} {p[4]} {rel(int(p[0]) // 1_000_000):.3f}")
    k6 = open(f"{d}/k6.txt").read()
    m = re.search(r"http_reqs\D+(\d+)", k6); dropped = re.search(r"dropped_iterations\D+(\d+)", k6)
    # k6 の console-output は time=… level=info msg="{…}" の形
    fails = []
    for l in open(f"{d}/fail.log"):
        m2 = re.search(r'msg="(.*)"$', l.strip())
        if m2: fails.append(json.loads(m2.group(1).encode().decode("unicode_escape")))
    c = collections.Counter((f["status"], f.get("err") or "") for f in fails)
    print(f"   total={m.group(1) if m else '?'} dropped={dropped.group(1) if dropped else 0} fail={len(fails)}")
    for k, v in sorted(c.items(), key=lambda x: -x[1]): print(f"     {v} status={k[0]} {k[1][:80]}")
    if fails: print(f"   fail span (start) {rel(min(f['start'] for f in fails)):.3f}〜{rel(max(f['start'] for f in fails)):.3f}s")
    for f in ["web.log", "web2.log"]:
        try:
            lines = open(f"{d}/{f}").read().splitlines()
            for l in lines:
                if "長い接続" in l or "Ready in" in l: print("  ", f, l.strip()[:120])
            if lines: print("  ", f, "last:", lines[-1][:160])
        except FileNotFoundError: pass
    edge = open(f"{d}/edge.log").read().splitlines()
    st = collections.Counter(re.search(r'" (\d{3}) upstream', l).group(1) for l in edge if ' upstream=' in l)
    retry = [l for l in edge if re.search(r'upstream=\S+, ', l)]
    errs = collections.Counter(re.sub(r'.*\d+#\d+: \*\d+ ', '', l).split(', client')[0] for l in edge if re.search(r'\[(warn|error)\]', l))
    print("   edge status", dict(st), "retried", len(retry))
    for k, v in errs.items(): print("   edge", v, k[:140])
    try:
        for l in open(f"{d}/sse.txt"):
            if l.startswith(("SUMMARY", "miss")): print("  ", l.strip())
        cuts = [(float(re.search(r"at=([\d.]+)", l).group(1)), re.search(r'reason="([^"]*)"', l).group(1)) for l in open(f"{d}/sse.txt") if l.startswith("cut")]
        if cuts:
            print("   sse cuts at", sorted(collections.Counter(round(a) for a, _ in cuts).items()), dict(collections.Counter(r for _, r in cuts)))
        lf = [l for l in open(f"{d}/sse.txt") if l.startswith("likefail")]
        if lf: print("   likefail", len(lf))
    except FileNotFoundError: pass
    print()

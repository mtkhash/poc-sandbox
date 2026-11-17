# day59 ステップ5: out5/<ラベル>/ の pages.ndjson・reports.ndjson・xss-ran.txt をまとめる
#   python3 stats5.py out5/*-[0-9]
import json, sys, os, collections
for d in sys.argv[1:]:
    if not os.path.exists(d + "/pages.ndjson"):
        continue
    rows = [json.loads(l) for l in open(d + "/pages.ndjson")]
    reps = [json.loads(l) for l in open(d + "/reports.ndjson")] if os.path.exists(d + "/reports.ndjson") else []
    x = open(d + "/xss-ran.txt").read().strip() if os.path.exists(d + "/xss-ran.txt") else "?"
    kinds = collections.Counter(f"{r.get('disposition')}:{r.get('directive')}" for r in reps)
    print(f"== {d} reports={len(reps)} {dict(kinds)} xss-ran(edge)={x}")
    for r in rows:
        if r["kind"] == "login":
            print(f"  login js={r['js']} ok={r['ok']}")
        else:
            inline = {k: v for k, v in r["byDir"].items() if k.endswith(":inline")}
            print(f"  {r['path']:<12} posts={r.get('visiblePosts')} hydrated={r['hydrated']} xss={r['xss']} sse={r['sse']} "
                  f"violations={r['violations']} inline={inline} softNav={r.get('softNav')} like={r.get('like')}")

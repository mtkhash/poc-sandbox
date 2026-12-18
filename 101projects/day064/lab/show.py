# day64 ステップ2: out2b.jsonl を、ラベルの前置きで絞って1行ずつ見る。 python3 show.py <前置き>
import json, sys
for l in open("out2b.jsonl"):
    r = json.loads(l)
    if not r["label"].startswith(sys.argv[1]): continue
    if r["op"] == "up": print(r["label"], "up", r["sec"]); continue
    print(r["label"], r.get("t", "back"), r["op"], "OK" if r["ok"] else "NG", r["status"], r["ms"], "" if r["ok"] else r["note"][:60])

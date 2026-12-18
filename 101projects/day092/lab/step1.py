# デプロイ頻度とリードタイム（day92 ステップ1）。prs.json（fetch.py）から計算する
import json, statistics as st, subprocess
from datetime import datetime
from collections import Counter
P = json.load(open("day092/lab/prs.json"))
t = lambda s: datetime.fromisoformat(s.replace("Z","+00:00"))
def kind(p):
    a = (p["author"] or {}).get("login","")
    return "Dependabot" if "dependabot" in a else "人"
def h(x): return x/3600
rows=[]
for p in P:
    cs=[c["commit"] for c in p["commits"]["nodes"]]
    first=min(t(c["authoredDate"]) for c in cs)
    firstc=min(t(c["committedDate"]) for c in cs)
    m=t(p["mergedAt"]); cr=t(p["createdAt"])
    rows.append(dict(n=p["number"],k=kind(p),lt=(m-first).total_seconds(),ltc=(m-firstc).total_seconds(),
        before=(cr-first).total_seconds(),after=(m-cr).total_seconds(),commits=p["commits"]["totalCount"],
        day=p["headRefName"].startswith("day") and kind(p)=="人",
        sns=any(f["path"].startswith("products/sns/") for f in p["files"]["nodes"]),m=m,title=p["title"]))
def stat(name, xs):
    xs=sorted(xs)
    if not xs: return
    q=lambda f: xs[min(len(xs)-1,int(f*len(xs)))]
    print(f"| {name} | {len(xs)} | {h(st.median(xs)):.2f} | {h(st.mean(xs)):.2f} | {st.mean(xs)/st.median(xs):.1f} | {h(q(.9)):.1f} | {h(max(xs)):.1f} |")
print("| 区分 | 件数 | 中央値(h) | 平均(h) | 平均/中央値 | 90%点(h) | 最大(h) |\n|---|---|---|---|---|---|---|")
for k in ["人","Dependabot"]: stat(k,[r["lt"] for r in rows if r["k"]==k])
stat("人: day の PR",[r["lt"] for r in rows if r["day"]])
stat("人: それ以外",[r["lt"] for r in rows if r["k"]=="人" and not r["day"]])
stat("Dependabot（committedDate 基準）",[r["ltc"] for r in rows if r["k"]=="Dependabot"])
stat("SNS を変えた PR",[r["lt"] for r in rows if r["sns"]])
print("\n負の値（マージより後の時刻のコミット）:",[r["n"] for r in rows if r["lt"]<0])
print("\n長い人の PR 上位5:")
for r in sorted([r for r in rows if r["k"]=="人"],key=lambda r:-r["lt"])[:5]: print(f"  #{r['n']} {h(r['lt']):.1f}h commits={r['commits']} {r['title'][:50]}")
# 頻度
span=(max(r["m"] for r in rows)-min(r["m"] for r in rows)).days+1
weeks=span/7
tags=subprocess.check_output(["git","tag","-l","day*"]).decode().split()
print(f"\n期間 {span} 日（{weeks:.1f} 週）")
print("| 数え方 | 回数 | 1週あたり | マージがあった日の割合 |\n|---|---|---|---|")
def freq(name, rs):
    days=len({r['m'].date() for r in rs})
    print(f"| {name} | {len(rs)} | {len(rs)/weeks:.1f} | {days/span:.0%} |")
freq("全マージ",rows); freq("人のマージ",[r for r in rows if r["k"]=="人"]); freq("SNS を変えたマージ",[r for r in rows if r["sns"]])
print(f"| タグ dayNN | {len(tags)} | (day25 以降) | |")
print("\n週ごとのマージ数:", sorted(Counter(r['m'].strftime('%G-W%V') for r in rows).items()))

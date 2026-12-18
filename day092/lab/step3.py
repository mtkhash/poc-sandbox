# 待ち時間と作業時間（day92 ステップ3）。prs.json・runs.json から計算する
import json, statistics as st
from datetime import datetime
P=json.load(open("day092/lab/prs.json")); R=json.load(open("day092/lab/runs.json"))
t=lambda s: datetime.fromisoformat(s.replace("Z","+00:00"))
GAP=3600  # コミットの間がこれより長ければ中断と数える
def union(iv):
    iv=sorted(iv); tot=0; cs=ce=None
    for s,e in iv:
        if cs is None or s>ce:
            if cs is not None: tot+=(ce-cs).total_seconds()
            cs,ce=s,e
        else: ce=max(ce,e)
    if cs is not None: tot+=(ce-cs).total_seconds()
    return tot
rows=[]
for p in P:
    bot="dependabot" in (p["author"] or {}).get("login","")
    day=p["headRefName"].startswith("day") and not bot
    cs=sorted(t(c["commit"]["authoredDate"]) for c in p["commits"]["nodes"])
    cr,m=t(p["createdAt"]),t(p["mergedAt"])
    first=cs[0]; lt=(m-first).total_seconds()
    # PR 作成前: コミットの間の長い空きを中断、それ以外と最後のコミット→作成を作業に
    pts=[x for x in cs if x<=cr]+[cr]
    gaps=[(b-a).total_seconds() for a,b in zip(pts,pts[1:])]
    idle=sum(g for g in gaps if g>GAP); work=sum(g for g in gaps if g<=GAP)
    runs=[(max(t(r["run_started_at"]),cr),min(t(r["updated_at"]),m)) for r in R
          if r["head_branch"]==p["headRefName"] and r["event"] in("pull_request","push") and cr<=t(r["updated_at"]) and t(r["run_started_at"])<=m]
    ci=union([(s,e) for s,e in runs if e>s]); after=(m-cr).total_seconds()
    rows.append(dict(k="Dependabot" if bot else ("day" if day else "人: それ以外"),lt=lt,work=work,idle=idle,ci=ci,wait=max(0,after-ci),after=after,nci=len(runs)))
print("合計に占める割合（区分ごとの全 PR の合計時間で割る）\n")
print("| 区分 | 件数 | 合計(h) | 作成前: 作業 | 作成前: 中断(>1h) | 作成後: CI | 作成後: 人の待ち |\n|---|---|---|---|---|---|---|")
for k in ["day","人: それ以外","Dependabot"]:
    rs=[r for r in rows if r["k"]==k]; L=sum(r["lt"] for r in rs)
    f=lambda key: f"{sum(r[key] for r in rs)/L:.1%}"
    print(f"| {k} | {len(rs)} | {L/3600:.0f} | {f('work')} | {f('idle')} | {f('ci')} | {f('wait')} |")
print("\n中央値（h）\n\n| 区分 | 作成後 | 作成後の CI | 作成後の人の待ち | CI が動かなかった PR |\n|---|---|---|---|---|")
for k in ["day","人: それ以外","Dependabot"]:
    rs=[r for r in rows if r["k"]==k]; md=lambda key: st.median(r[key] for r in rs)/3600
    print(f"| {k} | {md('after'):.2f} | {md('ci'):.2f} | {md('wait'):.2f} | {sum(1 for r in rs if r['nci']==0)} |")
# CI の長いワークフロー（PR の成功した実行の中央値）
print("\nPR で成功した実行の長さ（分、中央値・最大）")
by={}
for r in R:
    if r["event"]=="pull_request" and r["conclusion"]=="success":
        by.setdefault(r["name"],[]).append((t(r["updated_at"])-t(r["run_started_at"])).total_seconds()/60)
for n,xs in sorted(by.items(),key=lambda x:-st.median(x[1])): print(f"  {n}: {st.median(xs):.1f} / {max(xs):.1f}（{len(xs)} 回）")

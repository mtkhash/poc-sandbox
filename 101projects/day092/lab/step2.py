# 変更失敗率（A: main の CI の失敗）と復旧時間（day92 ステップ2）。prs.json・runs.json から計算する
import json
from datetime import datetime
P=json.load(open("day092/lab/prs.json")); R=json.load(open("day092/lab/runs.json"))
t=lambda s: datetime.fromisoformat(s.replace("Z","+00:00"))
bysha={p["mergeCommit"]["oid"]:p for p in P if p["mergeCommit"]}
main=[r for r in R if r["event"]=="push" and r["head_branch"]=="main"]
main.sort(key=lambda r:r["created_at"])
print("main への push の実行:",len(main))
print("\n| ワークフロー | 失敗した時刻 | 変更 | 次に成功するまで | 間の main の実行 |\n|---|---|---|---|---|")
for f in [r for r in main if r["conclusion"]=="failure"]:
    p=bysha.get(f["head_sha"]); who=f"#{p['number']} {p['title'][:30]}" if p else f"PR なし {f['head_sha'][:8]}"
    nxt=[r for r in main if r["name"]==f["name"] and r["created_at"]>f["created_at"] and r["conclusion"]=="success"]
    if nxt:
        d=(t(nxt[0]["updated_at"])-t(f["created_at"])).total_seconds()/3600
        between=len([r for r in main if r["name"]==f["name"] and f["created_at"]<r["created_at"]<nxt[0]["created_at"]])
        print(f"| {f['name']} | {f['created_at'][:16]} | {who} | {d:.2f}h | {between} |")
    else: print(f"| {f['name']} | {f['created_at'][:16]} | {who} | まだ | |")
# main で一度も結論が出なかったマージ（その sha の main の実行がすべて cancelled）
sha_runs={}
for r in main: sha_runs.setdefault(r["head_sha"],[]).append(r["conclusion"])
never=[s for s,c in sha_runs.items() if all(x=="cancelled" for x in c)]
print(f"\nmain の実行が動いたコミット {len(sha_runs)} 件のうち、すべて cancelled（main で確かめられなかった）: {len(never)}")
print("そのうち PR のマージ:",len([s for s in never if s in bysha]))
noci=[p for p in P if p["mergeCommit"] and p["mergeCommit"]["oid"] not in sha_runs]
print(f"マージ 299 件のうち、main で 1 つもワークフローが動かなかった: {len(noci)}")

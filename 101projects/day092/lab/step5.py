# 完了の定義のうち、記録から機械で確かめられる 5 つを day25〜91 に当てる（day92 ステップ5）
import json, re, subprocess, collections
P=json.load(open("day092/lab/prs.json"))
tags=set(subprocess.check_output(["git","tag"]).decode().split())
def tagged_commit(tag):
    return subprocess.check_output(["git","rev-list","-n1",tag]).decode().strip()
root=open("README.md").read()
by=collections.defaultdict(list)
for p in P:
    if "dependabot" in (p["author"] or {}).get("login",""): continue
    m=re.match(r"day0*(\d+)\b",p["headRefName"]) or re.match(r"day0*(\d+)\s*[:：]",p["title"])
    if m and 25<=int(m.group(1))<=91: by[int(m.group(1))].append(p)
DATE=re.compile(r"20\d\d-\d\d-\d\d|20\d\d/\d\d?/\d\d?|\d{1,2}月\d{1,2}日")
rows=[]; hits={}
for n in range(25,92):
    ps=by.get(n,[]); f=f"day{n:03d}/README.md"
    try: s=open(f).read()
    except FileNotFoundError: s=""
    sns=any(x["path"].startswith("products/sns/") for p in ps for x in p["files"]["nodes"])
    merges={p["mergeCommit"]["oid"] for p in ps if p["mergeCommit"]}
    t=f"day{n}"
    c1=(t in tags and tagged_commit(t) in merges) if sns else None
    c1b=(t in tags) if sns else None
    c2=f"(day{n:03d}/README.md)" in root
    c3=bool(re.search(r"## ステータス\s+完了",s))
    d=DATE.findall(s); c4=not d
    if d: hits[n]=d[:3]
    commits=max([p["commits"]["totalCount"] for p in ps] or [0])
    c5=commits>=3
    rows.append((n,sns,c1,c1b,c2,c3,c4,c5,commits,len(ps)))
print("| day | SNS | ①タグ(マージに) | ①タグ(ある) | ②Log | ③完了 | ④日付なし | ⑤3コミット以上 | 最大コミット | PR数 |")
print("|"+"---|"*10)
mark=lambda v: "—" if v is None else ("○" if v else "×")
for r in rows: print(f"| {r[0]} | {'○' if r[1] else ''} | {mark(r[2])} | {mark(r[3])} | {mark(r[4])} | {mark(r[5])} | {mark(r[6])} | {mark(r[7])} | {r[8]} | {r[9]} |")
def ok(r,strict): 
    c1=r[2] if strict else r[3]
    return (c1 is not False) and all(r[4:8])
print(f"\n5 つすべて（①はマージのコミットに付いているか）: {sum(ok(r,True) for r in rows)} / {len(rows)}")
print(f"5 つすべて（①はタグがあるか）: {sum(ok(r,False) for r in rows)} / {len(rows)}")
names=["①タグ(マージに)","①タグ(ある)","②Log","③完了","④日付なし","⑤3コミット以上"]
for i,nm in enumerate(names):
    vals=[r[2+i] for r in rows if r[2+i] is not None]
    print(f"{nm}: 欠け {sum(1 for v in vals if not v)} / {len(vals)}")
print("\n日付の例:",hits)

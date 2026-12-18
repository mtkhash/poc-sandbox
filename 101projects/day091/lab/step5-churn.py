"""SNS の Go のファイルごとに、変えたコミットの数とカバレッジを並べる（day91 ステップ5）。

カバレッジは、api の全テスト（本物の DB のテストを含む）を、全パッケージを対象に流したもの。生成したコード（oapi.gen.go）は除く。
変えたコミットの数は、名前の変更を追い（--follow）、マージのコミットを除く。
使い方: python3 step5-churn.py <カバレッジの記録（go test -coverpkg=./... -coverprofile）>
"""
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
API = ROOT / "products/sns/api"


def git(*a):
    return subprocess.run(["git", *a], cwd=ROOT, capture_output=True, text=True, check=True).stdout.split("\n")


# 同じ区間がテストのパッケージごとに出るので、どれか1つでも通れば通った行と数える
blocks = {}
for line in Path(sys.argv[1]).read_text().splitlines()[1:]:
    loc, stmts, hits = line.rsplit(" ", 2)
    n, hit = blocks.get(loc, (int(stmts), False))
    blocks[loc] = (n, hit or int(hits) > 0)
total, ran = {}, {}
for loc, (n, hit) in blocks.items():
    f = loc.split(":")[0].removeprefix("sns-api/")
    total[f] = total.get(f, 0) + n
    ran[f] = ran.get(f, 0) + (n if hit else 0)

files = []
for f in git("ls-files", "products/sns/api/*.go"):
    short = f.removeprefix("products/sns/api/")
    if not f or f.endswith("_test.go") or f.endswith("oapi.gen.go") or not total.get(short):
        continue
    commits = sum(bool(x) for x in git("log", "--no-merges", "--follow", "--format=%h", "--", f))
    files.append((commits, short, total[short], ran[short]))
files.sort(key=lambda x: (-x[0], x[1]))


def cov(fs):
    return sum(f[3] for f in fs) / sum(f[2] for f in fs)


for c, f, t, r in files[:20]:
    print(f"{c:3} 回  {r / t:6.1%}  {t:4} 文  {f}")
print(f"上位 10: 文の合計で {cov(files[:10]):.1%}、ファイルの平均で {sum(f[3] / f[2] for f in files[:10]) / 10:.1%}")
rest = files[10:]
print(f"ほか {len(rest)}: 文の合計で {cov(rest):.1%}、ファイルの平均で {sum(f[3] / f[2] for f in rest) / len(rest):.1%}")
print(f"全体: {cov(files):.1%}（{len(files)} ファイル）")
kinds = {"core": "/core/", "pg": "/adapter/pg/", "httpapi": "/adapter/httpapi/"}
for k, part in kinds.items():
    fs = [f for f in files if part in f[1]]
    print(f"{k}: {len(fs)} ファイル、{cov(fs):.1%}、平均 {sum(f[0] for f in fs) / len(fs):.1f} 回")
fs = [f for f in files if "/" not in f[1]]
print(f"起動の組み立て（api/*.go）: {len(fs)} ファイル、{cov(fs):.1%}、平均 {sum(f[0] for f in fs) / len(fs):.1f} 回")

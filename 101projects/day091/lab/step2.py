"""見える範囲を1か所ずつ壊し、既存のテストと全組合せのどちらが見つけるかを数える（day91 ステップ2）。

products/sns/api を作業用のフォルダに複製して壊すので、元のコードは変えない。DB は手元の compose（127.0.0.1:5436）。
使い方: python3 step2.py <作業用のフォルダ>    # step2.txt と step2.json を書く
step2.json は、mutant ごとに全組合せで落ちた組の名前（ステップ3で、絞った組合せの強さを計算するのに使う）
"""
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

LAB = Path(__file__).resolve().parent
API = LAB.parents[1] / "products/sns/api"
PG = "internal/social/internal/adapter/pg/"
VIS, POST, AI, CORE = PG + "visibility.go", PG + "post.go", PG + "ai.go", "internal/social/internal/core/post/post.go"

# (番号, 種類, 説明, ファイル, その関数の始まり, 元, 後)。元は、関数の始まりより後で最初に当たる所
M = [
    ("C1", "共通", "承認済みの条件を消す（承認待ちにも見える）", VIS, "const canSeeSQL", " AND f.status = 'accepted'", ""),
    ("C2", "共通", "フォローの向きを逆にする", VIS, "const canSeeSQL", "f.follower_id = $1 AND f.followee_id = u.id", "f.followee_id = $1 AND f.follower_id = u.id"),
    ("C3", "共通", "本人の条件を消す", VIS, "const canSeeSQL", " OR u.id = $1", ""),
    ("C4", "共通", "公開の条件を消す", VIS, "const canSeeSQL", "NOT u.is_private OR ", ""),
    ("C5", "共通", "隠した投稿を本人にも出さない", VIS, "const shownSQL", " OR p.author_id = $1", ""),
    ("C6", "共通", "隠した投稿を全員に出す", VIS, "const shownSQL", "p.hidden_at IS NULL", "true"),
    ("E1", "口ごと", "Get に隠した投稿の条件がない", POST, "func getPost", " AND `+shownSQL", "`"),
    ("E2", "口ごと", "Author に隠した投稿の条件がない", POST, ") Author(", " AND `+shownSQL", "`"),
    ("E3", "口ごと", "Like に鍵の条件がない", POST, ") Like(", "`+canSeeSQL+`", "true"),
    ("E4", "口ごと", "Like に隠した投稿の条件がない", POST, ") Like(", " AND `+shownSQL", "`"),
    ("E5", "口ごと", "LikeParts に隠した投稿の条件がない", POST, ") LikeParts(", " AND `+shownSQL", "`"),
    ("E6", "口ごと", "UserPosts に隠した投稿の条件がない", POST, ") UserPosts(", "`+shownSQL+`", "true"),
    ("E7", "口ごと", "UserPosts が鍵の答えを見ない（core）", CORE, ") UserPosts(", "if !canSee {", "if false && !canSee {"),
    ("E8", "口ごと", "Timeline に承認済みの条件がない", POST, ") Timeline(", " AND status = 'accepted'", ""),
    ("E9", "口ごと", "Timeline に隠した投稿の条件がない", POST, ") Timeline(", "`+shownSQL+`", "true"),
    ("E10", "口ごと", "Entries に承認済みの条件がない", POST, ") Entries(", " AND status = 'accepted'", ""),
    ("E11", "口ごと", "Entries に隠した投稿の条件がない", POST, ") Entries(", "`+shownSQL+`", "true"),
    ("E12", "口ごと", "Search に鍵の条件がない", AI, ") Search(", "`+canSeeSQL+`", "true"),
    ("X1", "重なり", "Get が、鍵 × 承認済み × 隠した投稿の時だけ見せる", POST, "func getPost", "AND `+shownSQL",
     "AND (`+shownSQL+` OR (u.is_private AND EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = $1 AND f.followee_id = u.id AND f.status = 'accepted')))`"),
    ("Q1", "等価", "Timeline に canSeeSQL を重ねる", POST, ") Timeline(", "`+shownSQL+`", "`+shownSQL+` AND `+canSeeSQL+`"),
]

ENVIRON = {**os.environ, "TEST_DATABASE_URL": "postgres://app:app@127.0.0.1:5436/sns",
           "TEST_SOCIAL_DATABASE_URL": "postgres://sns_social:sns_social@127.0.0.1:5436/sns"}
TABLE = "TestVisibilityDecisionTable"


def run(work, *args):
    r = subprocess.run(["go", "test", "-count=1", "-v", *args], cwd=work, env=ENVIRON, capture_output=True, text=True)
    out = r.stdout + r.stderr
    if "[build failed]" in out or "[setup failed]" in out:
        sys.exit("ビルドできない:\n" + out[-3000:])
    return r.returncode, re.findall(r"^\s*--- FAIL: (\S+)", out, re.M)


def existing(work):
    return run(work, "-skip", TABLE, "./internal/social/...")


def table(work):
    code, failed = run(work, "-run", TABLE, "./" + PG)
    return code, [f.split("/", 1)[1] for f in failed if "/" in f]


def main():
    work = Path(sys.argv[1]).resolve() / "api"
    if work.exists():
        sys.exit(f"{work} がもうある")
    shutil.copytree(API, work)
    for name, f in (("既存", existing), ("全組合せ", table)):
        code, failed = f(work)
        if code != 0:
            sys.exit(f"壊す前から {name} が落ちている: {failed}")
    rows, record = [], {}
    for no, kind, desc, file, start, old, new in M:
        p = work / file
        src = p.read_text()
        at = src.index(old, src.index(start))
        p.write_text(src[:at] + new + src[at + len(old):])
        (ec, ef), (tc, tf) = existing(work), table(work)
        p.write_text(src)
        record[no] = {"kind": kind, "desc": desc, "existing": ef, "table": tf}
        rows.append(f"{no:4} {kind:4} 既存={'見つけた' if ec else '見逃した'} 全組合せ={'見つけた' if tc else '見逃した'}（{len(tf):3} 通り） {desc}"
                    + (f"  ← {', '.join(ef)}" if ef else ""))
        print(rows[-1], flush=True)
    for kind in ("共通", "口ごと", "重なり", "等価"):
        of = [r for r in record.values() if r["kind"] == kind]
        rows.append(f"{kind}: 既存 {sum(bool(r['existing']) for r in of)} / {len(of)}・全組合せ {sum(bool(r['table']) for r in of)} / {len(of)}")
        print(rows[-1])
    (LAB / "step2.txt").write_text("\n".join(rows) + "\n")
    (LAB / "step2.json").write_text(json.dumps(record, ensure_ascii=False, indent=1) + "\n")


main()

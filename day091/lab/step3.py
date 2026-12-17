"""326 通りを絞った時に、ステップ2の 19 個のバグを何個見つけるかを計算する（day91 ステップ3）。

step2.json（バグごとに、狂う組合せの名前）を使う。選んだ組合せがその中の1つでも含めば、見つけたと数える。
ペアワイズ・ランダム・規則 × 口は、くじ引きを変えて 1,000 回作り、平均と幅を出す。
使い方: python3 step3.py > step3.txt
"""
import importlib
import json
import random
import sys
from itertools import combinations
from pathlib import Path

sys.dont_write_bytecode = True
LAB = Path(__file__).resolve().parent
sys.path.insert(0, str(LAB))
step1 = importlib.import_module("step1-existing")

N = 1000
CASES = step1.all_cases()
BUGS = {k: set(v["table"]) for k, v in json.loads((LAB / "step2.json").read_text()).items() if v["kind"] != "等価"}


def values(name):
    """組合せの名前を、条件の値の組に分ける（口・見る人・out・in・アカウント・投稿）"""
    entry, rest = name.split("/")
    return (entry, *rest.split(","))


VALUES = {c: values(c) for c in CASES}


def tuples(case, k):
    return {(idx, tuple(VALUES[case][i] for i in idx)) for idx in combinations(range(6), k)}


def cover(k, rng):
    """k 個の条件の組が、起きうるものはすべて1回は出るように選ぶ。まだ出ていない組を最も多く含む組合せを、1つずつ足す"""
    per = COVER[k]
    left = set().union(*per.values())
    chosen = []
    while left:
        gain = {c: len(per[c] & left) for c in CASES}
        best = max(gain.values())
        c = rng.choice([c for c in CASES if gain[c] == best])
        chosen.append(c)
        left -= per[c]
    return chosen


COVER = {k: {c: tuples(c, k) for c in CASES} for k in (2, 3)}


def rule(case, split):
    """デシジョンテーブルの規則。split なら、「それ以外・鍵」を承認待ちとそれより外に分ける"""
    _, viewer, out, _, account, shown = VALUES[case]
    if viewer == "self":
        return "本人"
    if out == "out=accepted":
        return "承認済み・" + shown
    if account == "public":
        return "公開・" + shown
    return "鍵・承認待ち" if split and out == "out=pending" else "鍵"


def by_rule(rng, split):
    groups = {}
    for c in CASES:
        groups.setdefault((VALUES[c][0], rule(c, split)), []).append(c)
    return [rng.choice(g) for g in groups.values()]


# 見せる理由・止める理由が1つだけになる状態（見る人, out, アカウント, 投稿）。規則 × 口で、理由が重なる代表を引くと
# 付け忘れが隠れる（masking）のを見てから足した
SINGLE = {
    ("other", "none", "public", "shown"),       # 見せる理由が「公開」だけ
    ("self", "none", "private", "hidden"),      # 「本人」だけ
    ("other", "accepted", "private", "shown"),  # 「承認済み」だけ
    ("other", "none", "private", "shown"),      # 止める理由が「鍵」だけ（フォローなし）
    ("other", "pending", "private", "shown"),   # 「鍵」だけ（承認待ち）
    ("other", "none", "public", "hidden"),      # 「隠した」だけ（公開）
    ("other", "accepted", "private", "hidden"),  # 「隠した」だけ（承認済み）
}


def single():
    out = []
    for c in CASES:
        _, viewer, o, i, account, shown = VALUES[c]
        if i == "in=none" and (viewer, o.removeprefix("out="), account, shown) in SINGLE:
            out.append(c)
    return out


def found(cases):
    s = set(cases)
    return {b for b, broken in BUGS.items() if broken & s}


def trial(label, make, n=N):
    sizes, hits, per = [], [], dict.fromkeys(BUGS, 0)
    for seed in range(n):
        cases = make(random.Random(seed))
        f = found(cases)
        sizes.append(len(cases))
        hits.append(len(f))
        for b in f:
            per[b] += 1
    miss = ", ".join(f"{b} {per[b] / n:.0%}" for b in BUGS if per[b] < n)
    print(f"{label}: {sum(sizes) / n:.1f} 件（{min(sizes)}〜{max(sizes)}）、見つけた {sum(hits) / n:.1f} / {len(BUGS)}（{min(hits)}〜{max(hits)}）、"
          f"全部見つけた回 {sum(h == len(BUGS) for h in hits) / n:.0%}")
    print(f"    見つけた回が 100% でないバグ: {miss or 'なし'}")
    return round(sum(sizes) / n)


def smallest():
    """この 19 個だけを見つける組合せを、欲張りに選ぶ（答えを知ってから選んだ時の件数）"""
    left, chosen = set(BUGS), []
    while left:
        c = max(CASES, key=lambda c: sum(c in BUGS[b] for b in left))
        chosen.append(c)
        left -= {b for b in left if c in BUGS[b]}
    return chosen


have = step1.existing()
print(f"全組合せ: {len(CASES)} 件、{len(found(CASES))} / {len(BUGS)}")
print(f"既存の DB のテストの組合せ: {len(have)} 件、{len(found(have))} / {len(BUGS)}")
two = trial("ペアワイズ", lambda r: cover(2, r))
trial(f"ランダム（{two} 件）", lambda r: r.sample(CASES, two))
three = trial("3条件の組", lambda r: cover(3, r), 200)
trial(f"ランダム（{three} 件）", lambda r: r.sample(CASES, three))
rules = trial("規則 × 口", lambda r: by_rule(r, False))
trial(f"ランダム（{rules} 件）", lambda r: r.sample(CASES, rules))
trial("規則 × 口（承認待ちを分ける）", lambda r: by_rule(r, True))
one = single()
print(f"理由が1つだけの代表 × 口: {len(one)} 件、{len(found(one))} / {len(BUGS)}")
print(f"答えを知ってから選ぶ: {len(smallest())} 件、{len(BUGS)} / {len(BUGS)}")

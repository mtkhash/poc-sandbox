"""既存の DB のテスト（pg_test.go）が確かめている組合せを、全組合せ（326）と同じ名前で書き出す（day91 ステップ1）。

テストのコードを読んで写したもの。posts.Visibility は、その人の投稿（UserPosts）の鍵の確かめなので UserPosts に数える。
使い方: python3 step1-existing.py            # 口ごとの件数
        python3 step1-existing.py --list     # 名前の一覧
"""
import sys
from collections import Counter

DIRECT = ["Get", "Author", "LikeParts", "UserPosts", "Profile"]  # ログインなしでも呼べる
LOGIN = ["Like", "Search", "Timeline", "Entries"]


def all_cases():
    out = []
    for account in ("public", "private"):
        for shown in ("shown", "hidden"):
            people = [("anon", "none", "none"), ("self", "none", "none")]
            people += [("other", o, i) for o in ("none", "pending", "accepted") for i in ("none", "pending", "accepted")
                       if not (o == "pending" and account == "public")]
            for v, o, i in people:
                for e in DIRECT + ([] if v == "anon" else LOGIN):
                    out.append(f"{e}/{v},out={o},in={i},{account},{shown}")
    return out


def existing():
    s = set()
    # TestPrivateAccountPostsAreVisibleOnlyToAcceptedFollowersAndSelf
    for v, o in (("self", "none"), ("other", "accepted"), ("other", "pending"), ("other", "none"), ("anon", "none")):
        for e in DIRECT + ([] if v == "anon" else ["Like", "Search"]):
            s.add(f"{e}/{v},out={o},in=none,private,shown")
    for o in ("accepted", "pending"):
        s.add(f"Timeline/other,out={o},in=none,private,shown")
    # TestRecheckedBlockHidesPostFromOthers
    s |= {"Timeline/other,out=accepted,in=none,public,shown", "Timeline/other,out=accepted,in=none,public,hidden",
          "Get/anon,out=none,in=none,public,hidden", "Search/other,out=accepted,in=none,public,hidden",
          "UserPosts/self,out=none,in=none,public,hidden"}
    # TestReviewDecideHidesAndRestores
    s |= {"Get/anon,out=none,in=none,public,hidden", "Get/anon,out=none,in=none,public,shown"}
    return s


if __name__ == "__main__":
    full, have = all_cases(), existing()
    assert len(full) == len(set(full)) == 326 and have <= set(full)
    if "--list" in sys.argv:
        print("\n".join(c for c in full if c in have))
        sys.exit()
    total, got = Counter(c.split("/")[0] for c in full), Counter(c.split("/")[0] for c in have)
    for e in DIRECT + LOGIN:
        print(f"{e:10} {got[e]:3} / {total[e]}")
    print(f"{'合計':8} {len(have):3} / {len(full)}  {len(have) / len(full):.1%}")
    for name in ("private,shown", "private,hidden", "public,shown", "public,hidden"):
        print(f"{name:15} {sum(c.endswith(name) for c in have):3} / {sum(c.endswith(name) for c in full)}")
    print(f"逆向きのフォローあり {sum('in=none' not in c for c in have)} / {sum('in=none' not in c for c in full)}")

#!/usr/bin/env python3
"""day90 ステップ5: 名前を消した写し（人の番号と、丸めた投稿の時刻）から、公開の投稿 k 件の時刻を知る人が本人を1人に絞れる割合。
  docker exec sns90-db-1 psql -U app -d sns -Atc "copy (…) to stdout" | python3 step5-reid.py   （人の番号 TAB 秒）"""
import collections, random, sys
random.seed(90)
rows = [tuple(map(int, l.split("\t"))) for l in sys.stdin]
for name, unit in (("1時間", 3600), ("1日", 86400), ("1週間", 604800)):
    who, mine = collections.defaultdict(set), collections.defaultdict(list)
    for u, t in rows: who[t // unit].add(u); mine[u].append(t // unit)
    users = random.sample([u for u, p in mine.items() if len(p) >= 10], 2000)
    for k in (2, 3, 4, 5, 10):
        n, cand = 0, []
        for u in users:
            s = sorted((who[h] for h in random.sample(mine[u], k)), key=len)
            c = set.intersection(*s); cand.append(len(c)); n += len(c) == 1
        print(f"{name}\t{k}件\t1人に絞れた {n/20:.1f}%\t候補の中央値 {sorted(cand)[1000]} 人", flush=True)

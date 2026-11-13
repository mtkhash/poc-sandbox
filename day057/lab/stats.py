# day57 ステップ5: 流しっぱなしの docker stats を読み、受け取った時刻を付けて「時刻 名前 CPU% メモリ(MiB)」で書く
#   docker stats --format '{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}' sns-api-1 sns-db-1 | python3 -u stats.py
import re
import sys
import time

for line in sys.stdin:
    line = re.sub(r"\x1b\[[0-9;]*[A-Za-z]", "", line).strip()  # 画面を消す制御文字を落とす
    if not line:
        continue
    name, cpu, mem = line.split("\t")
    v = mem.split(" / ")[0]
    if "--" in v or "--" in cpu:  # コンテナが止まった時（day57 ステップ6 の OOM）
        continue
    m = float(re.sub(r"[A-Za-z]", "", v))
    m = m * 1024 if "GiB" in v else m / 1024 if "KiB" in v else m
    print(f"{time.time():.1f}\t{name}\t{cpu.rstrip('%')}\t{m:.1f}", flush=True)

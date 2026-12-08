"""day73 ステップ2: 冷えた起動。curl で TTFB（最初のバイトまで）を測り、応答の instance・hits で冷えた台を見分ける。

  python3 step2.py cloudrun 5   … concurrency 1・最大5台にして、5本を同時に送る（新しく起きた台が冷えた起動）
  python3 step2.py workers 10   … 新しい版をデプロイした直後に、新しい接続で10本を順に送る
どちらも ?hold=500 で 500ms 待たせ、表の TTFB からは引いて出す。
"""
import json, subprocess, sys, time, concurrent.futures as cf, pathlib

HOLD = 500
here = pathlib.Path(__file__).parent
fmt = '%{time_namelookup} %{time_connect} %{time_appconnect} %{time_starttransfer} %{time_total}\\n'

def probe(url):
    out = subprocess.run(["curl", "-s", "-w", "\n" + fmt, f"{url}/?hold={HOLD}"], capture_output=True, text=True).stdout
    body, timing = out.rsplit("\n", 2)[0], out.rsplit("\n", 2)[1]
    dns, conn, tls, ttfb, total = (float(x) * 1000 for x in timing.split())
    b = json.loads(body)
    return dict(instance=b["instance"], hits=b["hits"], uptime=b.get("uptimeMs"), tls=round(tls - conn), ttfb=round(ttfb - HOLD), where=b["where"], version=b["version"])

def show(rows, label):
    for r in rows:
        print(label, json.dumps(r, ensure_ascii=False), flush=True)

target, n = sys.argv[1], int(sys.argv[2])
url = (here / f"logs/{target}-url").read_text().strip()
if target == "cloudrun":
    rows = list(cf.ThreadPoolExecutor(n).map(lambda _: probe(url), range(n)))
    show(rows, "同時")
    time.sleep(2)
    show([probe(url) for _ in range(5)], "後で順に")
else:
    v = f"c{int(time.time())}"
    subprocess.run(["npx", "wrangler", "deploy", "--var", f"VERSION:{v}"], cwd=here / "worker", capture_output=True)
    show([probe(url) for _ in range(n)], "直後")

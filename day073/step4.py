"""day73 ステップ4: D1 と KV。
  python3 step4.py speed   … 米国東部の測る係から /d1 と /kv を10回ずつ（各1回温めてから）。手元（東京）からも同じく
  python3 step4.py stale   … 米国（IAD）に古い値の写しを作らせ、東京（NRT）から新しい値を書き、米国から1秒おきに読む（3回）
"""
import json, statistics as st, subprocess, sys, time, pathlib, urllib.parse

here = pathlib.Path(__file__).parent
W = (here / "logs/workers-url").read_text().strip()
P = (here / "logs/prober-url").read_text().strip()
LAB = (here / "logs/lab-token").read_text().strip()
TOKEN = subprocess.run(["gcloud", "auth", "print-identity-token"], capture_output=True, text=True).stdout.strip()

def from_us(path, n):
    q = urllib.parse.urlencode({"url": W + path, "n": n})
    out = subprocess.run(["curl", "-s", "-H", f"Authorization: Bearer {TOKEN}", f"{P}/probe?{q}"], capture_output=True, text=True).stdout
    return [dict(ttfb=r["ttfb"], **json.loads(r["body"])) for r in json.loads(out)["results"]]

def from_tokyo(path, n):
    rows = []
    for _ in range(n):
        out = subprocess.run(["curl", "-s", "-w", "\n%{time_starttransfer}", W + path], capture_output=True, text=True).stdout
        body, t = out.rsplit("\n", 1)
        rows.append(dict(ttfb=round(float(t) * 1000), **json.loads(body)))
    return rows

def summary(label, rows):
    t = [r["ttfb"] for r in rows]; m = [r["ms"] for r in rows]
    print(f"{label}: TTFB 中央値 {st.median(t):.0f}ms（{min(t)}-{max(t)}）/ Worker の中 中央値 {st.median(m):.0f}ms（{min(m)}-{max(m)}）/ colo {rows[0]['colo']}", flush=True)

if sys.argv[1] == "speed":
    for path in ["/d1", "/kv"]:
        from_us(path, 1); summary(f"米国 {path}", from_us(path, 10))
        from_tokyo(path, 1); summary(f"東京 {path}", from_tokyo(path, 10))
else:
    for rnd in range(1, 4):
        key = f"s{int(time.time())}"
        subprocess.run(["curl", "-s", "-XPOST", "-H", f"x-lab-token: {LAB}", f"{W}/kv/put?key={key}&val=old"], capture_output=True)
        time.sleep(2)
        first = from_us(f"/kv?key={key}", 2)          # 米国に写しを作らせる（old が見えるはず）
        new = f"new{rnd}"
        subprocess.run(["curl", "-s", "-XPOST", "-H", f"x-lab-token: {LAB}", f"{W}/kv/put?key={key}&val={new}"], capture_output=True)
        t0 = time.time()
        tokyo = from_tokyo(f"/kv?key={key}", 1)[0]["val"]  # 書いた拠点ですぐ見えるか
        seen = None
        while time.time() - t0 < 180:
            if from_us(f"/kv?key={key}", 1)[0]["val"] == new:
                seen = time.time() - t0; break
            time.sleep(1)
        print(f"回 {rnd}: 書く前に米国で見えた値={[r['val'] for r in first]} / 書いた直後の東京={tokyo} / 米国で新しい値が見えるまで={'%.1fs' % seen if seen else '180s 以上'}", flush=True)

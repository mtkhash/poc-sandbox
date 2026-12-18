"""day55 ステップ3: 書き直す（縮める）とデコード爆弾。
引数 bomb <ファイル名> で爆弾を1つ送り、api の確保した量・コンテナのメモリの最大・落ちたかを見る（UPLOAD_MAX_PIXELS=off で縛らない）"""
import json, os, subprocess, sys, threading, time
from lib import call, login, put
from lib import IMG, complete, media_bytes, upload

SNS = os.path.join(os.path.dirname(os.path.abspath(__file__)), "../products/sns")


def log(msg):
    out = subprocess.run(["docker", "compose", "logs", "api", "--since", "30s"], capture_output=True, text=True, cwd=SNS).stdout
    return [json.loads(l.split("| ", 1)[1]) for l in out.splitlines() if msg in l]


def timed(u):
    t0 = time.perf_counter()
    s, b = complete(u)
    return s, b, (time.perf_counter() - t0) * 1000


if sys.argv[1:2] == ["bomb"]:
    data = open(os.path.join(IMG, sys.argv[2]), "rb").read()
    u = upload(data, ct="image/png")
    peak, done = [0], [False]

    def watch():  # コンテナのメモリを 0.2 秒ごとに見る
        while not done[0]:
            r = subprocess.run(["docker", "stats", "--no-stream", "--format", "{{.MemUsage}}", "sns-api-1"], capture_output=True, text=True).stdout.split("/")[0].strip()
            if r.endswith("GiB"):
                peak[0] = max(peak[0], float(r[:-3]) * 1024)
            elif r.endswith("MiB"):
                peak[0] = max(peak[0], float(r[:-3]))
            time.sleep(0.2)

    t = threading.Thread(target=watch)
    t.start()
    try:
        s, b, ms = timed(u)
    except Exception as e:  # 接続が切れた（コンテナが落ちた）
        s, b, ms = "切断", {"detail": str(e)}, 0
    done[0] = True
    t.join()
    st = json.loads(subprocess.run(["docker", "inspect", "sns-api-1", "--format", "{{json .State}}"], capture_output=True, text=True).stdout)
    print(f"{sys.argv[2]}（{len(data)} バイト）: {s} {b.get('detail') or b.get('contentType')}、{ms:.0f}ms、"
          f"コンテナのメモリの最大 {peak[0]:.0f}MiB、動いているか {st['Running']}、OOMKilled {st['OOMKilled']}")
    print("api のログ:", log("image processed")[-1:] if st["Running"] else "-")
    sys.exit()

print("| 試したこと | 結果 |")
print("|---|---|")
jpg = open(os.path.join(IMG, "photo.jpg"), "rb").read()
u = upload(jpg)
s, b, ms = timed(u)
p = log("image processed")[-1]
print(f"| 4000×3000 の JPEG | {s} {b['contentType']} {b['width']}×{b['height']}、complete {ms:.0f}ms（展開 {p['decodeMs']}ms・縮めて書く {p['resizeEncodeMs']}ms・確保 {p['allocMiB']}MiB） |")
for name in ("display", "thumb"):
    d = media_bytes(f"{u['key'].split('/')[0]}/{u['id']}/{name}.jpg")
    print(f"| 　→ {name}.jpg | {len(d)} バイト |")

pngb = open(os.path.join(IMG, "photo.png"), "rb").read()
u = upload(pngb, ct="image/png")
s, b, ms = timed(u)
print(f"| 1200×900 の PNG | {s} {b['contentType']} {b['width']}×{b['height']}、{ms:.0f}ms |")

poly = open(os.path.join(IMG, "polyglot.jpg"), "rb").read()
u = upload(poly)
s, b, ms = timed(u)
d = media_bytes(f"{u['key'].split('/')[0]}/{u['id']}/display.jpg")
print(f"| polyglot | {s}、書き直した物に `<script>`: {b'<script>' in d} |")

u = upload(b"RIFF\x24\x00\x00\x00WEBPVP8 " + bytes(32), ct="image/webp")
s, b, ms = timed(u)
print(f"| 先頭だけ WebP の壊れた物 | {s} {b.get('detail')} |")

for name in ("bomb-gray.png", "bomb-rgba.png"):
    data = open(os.path.join(IMG, name), "rb").read()
    u = upload(data, ct="image/png")
    s, b, ms = timed(u)
    print(f"| {name}（{len(data)} バイト）、上限 4000 万画素 | {s} {b.get('detail')}、{ms:.0f}ms |")

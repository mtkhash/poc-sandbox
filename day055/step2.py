"""day55 ステップ2: 中身で種類を確かめ、隔離から公開へ移す。
引数 race で、確かめてから写すまでの間に差し替える（api を LAB_UPLOAD_PAUSE=3s で起動しておく。LAB_UPLOAD_NO_IF_MATCH=1 で ETag を条件にしない）"""
import os, subprocess, sys, threading, time
from lib import call, login, post, put

HERE = os.path.dirname(os.path.abspath(__file__))
IMG = os.path.join(HERE, "makeimg", "out")
tok = login()
ENV = {**os.environ, "AWS_ACCESS_KEY_ID": "local-only-storage-key", "AWS_SECRET_ACCESS_KEY": "local-only-storage-secret-sns", "AWS_DEFAULT_REGION": "us-east-1"}


def s3(*args):
    r = subprocess.run(["aws", "--endpoint-url", "http://localhost:9100", "s3api", *args], capture_output=True, text=True, env=ENV)
    return r.returncode, r.stdout


def media_bytes(key):
    path = os.path.join(HERE, "makeimg", "out", "_got")
    s3("get-object", "--bucket", "sns-media", "--key", key, path)
    with open(path, "rb") as f:
        return f.read()


def upload(body, ct="image/jpeg", how="put", token=tok):
    s, u, _ = call("POST", "/uploads", {"contentType": ct, "size": len(body)}, token)
    assert s == 201, (s, u)
    s, raw, _ = put(u["put"], body) if how == "put" else post(u["post"], body)
    assert s in (200, 204), (s, raw)
    return u


def complete(u, token=tok):
    s, b, _ = call("POST", f"/uploads/{u['id']}/complete", None, token)
    return s, b


def row(name, s, b, extra=""):
    detail = b.get("contentType") if s == 200 else b.get("detail")
    print(f"| {name} | {s} {detail} {extra}|")


def read_log():
    out = subprocess.run(["docker", "compose", "logs", "api", "--since", "5s"], capture_output=True, text=True, cwd=os.path.join(HERE, "../products/sns")).stdout
    return [l.split('"bytes":')[1].split("}")[0] for l in out.splitlines() if "storage read" in l]


if sys.argv[1:] == ["race"]:
    jpg = open(os.path.join(IMG, "photo.jpg"), "rb").read()
    u = upload(jpg, how="post")
    got = {}
    t = threading.Thread(target=lambda: got.update(r=complete(u)))
    t.start()
    time.sleep(1)  # 確かめ終わって止まっている間に、同じ送り先で HTML に差し替える
    s, _, _ = post(u["post"], b"<html><script>alert(document.domain)</script></html>")
    t.join()
    s2, b = got["r"]
    print(f"差し替え: {s}、complete: {s2} {b.get('contentType') or b.get('detail')}")
    if s2 == 200:
        print("公開された物の先頭:", media_bytes(u["key"] + ".jpg")[:20])
    sys.exit()

print("| 試したこと | 結果 |")
print("|---|---|")
html = b"<html><script>alert(document.domain)</script></html>"
u = upload(html, how="post")
s, b = complete(u)
rc, _ = s3("head-object", "--bucket", "sns-incoming", "--key", u["key"])
row("HTML（image/jpeg と名乗る）", s, b, f"隔離に残るか: {'残る' if rc == 0 else '消えた'} ")

jpg = open(os.path.join(IMG, "photo.jpg"), "rb").read()
u = upload(jpg)
time.sleep(0.2)
s, b = complete(u)
row(f"本物の JPEG（{len(jpg)} バイト）", s, b, f"Go が読んだ: {read_log()[-1:]} バイト ")
_, out = s3("head-object", "--bucket", "sns-media", "--key", u["key"] + ".jpg")
print(f"| 　→ 公開の置き場所 | {'image/jpeg' if 'image/jpeg' in out else out[:80]} |")
s, b = complete(u)
row("同じ id でもう一度 complete", s, b)

pngb = open(os.path.join(IMG, "photo.png"), "rb").read()
u = upload(pngb, ct="image/jpeg")
s, b = complete(u)
_, out = s3("head-object", "--bucket", "sns-media", "--key", u["key"] + ".png")
row("PNG（image/jpeg と名乗る）", s, b, f"公開の Content-Type: {'image/png' if 'image/png' in out else '?'} ")

poly = open(os.path.join(IMG, "polyglot.jpg"), "rb").read()
u = upload(poly)
s, b = complete(u)
tail = media_bytes(u["key"] + ".jpg")[-60:] if s == 200 else b""
row("JPEG の後ろに HTML（polyglot）", s, b, f"公開された物の末尾に script: {b'<script>' in tail} ")

webp = b"RIFF\x24\x00\x00\x00WEBPVP8 " + bytes(32)
u = upload(webp, ct="image/webp")
s, b = complete(u)
row("WebP の先頭だけの物（中身は壊れている）", s, b)

s, u, _ = call("POST", "/uploads", {"contentType": "image/jpeg", "size": 100}, tok)
s, b = complete(u)
row("置く前に complete", s, b)

other = login("day55other", "day55-other-password-xyz")
u = upload(jpg)
s, b = complete(u, token=other)
row("他人の id で complete", s, b)

#!/usr/bin/env python3
"""day90 ステップ4: 「使える」を外から確かめる。
  python3 check.py setup            証人（witness90）を作り、画像つきの投稿をする
  python3 check.py [待つ秒]         ログイン・自分の投稿の本文・画像・新しい投稿の4つを見る。全部通るまで待つ
"""
import json, struct, sys, time, urllib.error, urllib.request, zlib
API, NAME, PW, BODY = "http://127.0.0.1:8190", "witness90", "witness-password-day90-xyz", "復元訓練の目印の投稿"

def call(m, p, tok=None, body=None):
    h = {"Content-Type": "application/json"} if body is not None else {}
    if tok: h["Authorization"] = "Bearer " + tok
    r = urllib.request.Request(API + p, None if body is None else json.dumps(body).encode(), h, method=m)
    with urllib.request.urlopen(r, timeout=10) as f:
        t = f.read(); return json.loads(t) if t else None

def png():
    c = lambda t, d: struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d))
    raw = b"".join(b"\0" + b"\xff\0\0" * 8 for _ in range(8))
    return b"\x89PNG\r\n\x1a\n" + c(b"IHDR", struct.pack(">IIBBBBB", 8, 8, 8, 2, 0, 0, 0)) + c(b"IDAT", zlib.compress(raw)) + c(b"IEND", b"")

def setup():
    call("POST", "/users", None, {"name": NAME, "password": PW, "displayName": "証人"})
    t = call("POST", "/tokens", None, {"name": NAME, "password": PW})["accessToken"]
    img = png(); up = call("POST", "/uploads", t, {"contentType": "image/png", "size": len(img)})
    urllib.request.urlopen(urllib.request.Request(up["put"]["url"], img, up["put"].get("headers") or {"Content-Type": "image/png"}, method="PUT"))
    call("POST", f"/uploads/{up['id']}/complete", t)
    call("POST", "/posts", t, {"body": BODY, "mediaIds": [up["id"]]})

def verify():
    out, tok, posts = {}, None, []
    def step(k, f):
        try: out[k] = f()
        except urllib.error.HTTPError as e: out[k] = f"{e.code} {e.read()[:120].decode(errors='replace')}"
        except Exception as e: out[k] = type(e).__name__
    def login():
        nonlocal tok; tok = call("POST", "/tokens", None, {"name": NAME, "password": PW})["accessToken"]; return "ok"
    def body():
        nonlocal posts; posts = call("GET", f"/users/{NAME}/posts", tok); posts = posts if isinstance(posts, list) else posts.get("posts") or posts.get("items")
        return "ok" if any(p["body"] == BODY for p in posts) else f"本文が違う: {[p['body'] for p in posts][:2]}"
    def image():
        u = next(m["url"] for p in posts for m in p.get("media") or [])
        with urllib.request.urlopen(u, timeout=10) as f: return "ok" if len(f.read()) > 50 else "空"
    def write(): call("POST", "/posts", tok, {"body": "復元の後の投稿"}); return "ok"
    for k, f in (("ログイン", login), ("本文", body), ("画像", image), ("新しい投稿", write)): step(k, f)
    return out

if sys.argv[1:] == ["setup"]: setup()
end = time.time() + float(sys.argv[1] if sys.argv[1:2] and sys.argv[1] != "setup" else 0)
while True:
    r = verify()
    if all(v == "ok" for v in r.values()) or time.time() >= end: break
    time.sleep(0.5)
print(json.dumps(r, ensure_ascii=False)); sys.exit(any(v != "ok" for v in r.values()))

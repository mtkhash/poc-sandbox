"""day55 ステップ1: 署名付きの送り先（PUT と POST）で、何が縛れて何が縛れないか。
期限切れの確かめは UPLOAD_TTL=5s で api を起動した時だけ（引数 expire）"""
import json, os, subprocess, sys, time
from lib import call, code, login, post, put

tok = login()
MB = 1 << 20


def new(ct="image/jpeg", size=MB):
    t0 = time.perf_counter()
    s, b, raw = call("POST", "/uploads", {"contentType": ct, "size": size}, tok)
    assert s == 201, (s, b)
    return b, (time.perf_counter() - t0) * 1000, len(raw)


def row(name, s, raw=b""):
    print(f"| {name} | {s} {'' if s in (200, 204) else code(raw) if isinstance(s, int) else raw.decode()} |")


if sys.argv[1:] == ["expire"]:
    u, _, _ = new()
    time.sleep(6)
    s, raw, _ = put(u["put"], os.urandom(MB))
    row("PUT: 期限切れ（6秒後）", s, raw)
    s, raw, _ = post(u["post"], os.urandom(MB))
    row("POST: 期限切れ（6秒後）", s, raw)
    sys.exit()

# 発行の時間と、Go が返す大きさ（10 回の中央値）
times = sorted(new()[1] for _ in range(10))
u, _, n = new(size=10 * MB)
print(f"発行: 中央値 {times[5]:.1f}ms（API の往復ごと）、応答 {n} バイト")
print("PUT のヘッダー:", sorted(u["put"]["headers"]))
print("POST の値:", sorted(u["post"]["fields"]))
print()
print("| 試したこと | 結果 |")
print("|---|---|")

img = os.urandom(10 * MB)
t0 = time.perf_counter()
s, raw, _ = put(u["put"], img)
row(f"PUT: 10MB を署名どおりに（{(time.perf_counter() - t0) * 1000:.0f}ms）", s, raw)
s, raw, _ = put(u["put"], os.urandom(10 * MB))
row("PUT: 同じ URL で2回目", s, raw)

u, _, _ = new()
other = u["put"]["url"].replace(u["key"], u["key"].split("/")[0] + "/someone-else")
s, raw, _ = put({"url": other, "headers": u["put"]["headers"]}, os.urandom(MB))
row("PUT: パスを書き換え", s, raw)
s, raw, _ = put(u["put"], os.urandom(MB), **{"Content-Type": "text/html"})
row("PUT: Content-Type を text/html に", s, raw)
s, raw, _ = put(u["put"], os.urandom(20 * MB), **{"Content-Length": str(20 * MB)})
row("PUT: 1MB で署名して 20MB を送る（20MB と名乗る）", s, raw)
s, raw, _ = put(u["put"], os.urandom(20 * MB))
row("PUT: 1MB で署名して 20MB を送る（1MB と名乗ったまま）", s, raw)
s, raw, _ = put(u["put"], os.urandom(MB // 2), **{"Content-Length": str(MB // 2)})
row("PUT: 1MB で署名して 0.5MB を送る", s, raw)

u, _, _ = new()
html = b"<html><script>alert(document.domain)</script></html>"
s, raw, _ = post(u["post"], html)
row("POST: 中身が HTML、Content-Type は image/jpeg", s, raw)
r = subprocess.run(["aws", "--endpoint-url", "http://localhost:9100", "s3api", "head-object", "--bucket", "sns-incoming", "--key", u["key"]],
                   capture_output=True, text=True, env={**os.environ, "AWS_ACCESS_KEY_ID": "local-only-storage-key",
                                                         "AWS_SECRET_ACCESS_KEY": "local-only-storage-secret-sns", "AWS_DEFAULT_REGION": "us-east-1"})
print(f"| 　→ 置かれた物 | {json.loads(r.stdout)['ContentType']}・{json.loads(r.stdout)['ContentLength']} バイト |" if r.returncode == 0 else f"| head | {r.stderr.strip()} |")
s, raw, _ = post(u["post"], os.urandom(MB))
row("POST: 同じ送り先で2回目", s, raw)
s, raw, _ = post(u["post"], os.urandom(11 * MB))
row("POST: 上限（10MB）を超える 11MB", s, raw)
s, raw, _ = post(u["post"], os.urandom(MB), content_type="text/html")
row("POST: Content-Type を text/html に", s, raw)

import urllib.request
s = None
try:
    s = urllib.request.urlopen(f"http://localhost:9100/sns-incoming/{u['key']}").status
except urllib.error.HTTPError as e:
    s = e.code
print(f"| 署名なしで GET | {s} |")

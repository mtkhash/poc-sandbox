#!/usr/bin/env python3
"""day90: 複製の API に投稿を入れ続け、201 が返った時刻と本文の番号を残す。
  python3 post.py 毎秒の件数 秒 acked.tsv [http://127.0.0.1:8190]   （load0001〜0050 でログイン）"""
import json, sys, threading, time, urllib.request, uuid
rate, secs, path = float(sys.argv[1]), float(sys.argv[2]), sys.argv[3]
API = sys.argv[4] if len(sys.argv) > 4 else "http://127.0.0.1:8190"
def call(p, body, **h):
    r = urllib.request.Request(API + p, json.dumps(body).encode(), {"Content-Type": "application/json", **h})
    with urllib.request.urlopen(r, timeout=10) as f: return f.status, json.load(f)
toks = [call("/tokens", {"name": f"load{i:04d}", "password": "load-password-day57-xyz"})[1]["accessToken"] for i in range(1, 51)]
out, lock, errs = open(path, "a", buffering=1), threading.Lock(), []
def post(n):
    try:
        s, d = call("/posts", {"body": f"rpo の投稿 {n}。今日は朝から雨で、駅までの道がとても混んでいました。"}, **{"Authorization": "Bearer " + toks[n % 50], "Idempotency-Key": str(uuid.uuid4())})
        with lock: out.write(f"{time.time():.3f}\t{n}\t{d['id']}\n")
    except Exception as e: errs.append(repr(e))
print("start", flush=True)
t0, n = time.time(), 0
while time.time() - t0 < secs and len(errs) < 5:
    threading.Thread(target=post, args=(n,)).start(); n += 1
    time.sleep(max(0, t0 + n / rate - time.time()))
time.sleep(1); print(f"sent={n} errors={len(errs)} {errs[:1]}")

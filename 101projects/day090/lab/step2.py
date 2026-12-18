#!/usr/bin/env python3
"""day90 ステップ2: 画面（edge 経由の GET /）を 0.1 秒ごとに開きながら部品を作り直し、失敗した長さを数える。
  python3 step2.py cookies.txt api web db all     （イメージは先にビルドしておく）
失敗 = 200 でない・投稿が載っていない・5 秒で返らない。長さは、最初の失敗を送った時刻から、最後の失敗の次に通った分を送った時刻まで。"""
import subprocess, sys, threading, time, urllib.request, collections

COOKIE = open(sys.argv[1]).readline().strip()
COMPOSE = ["docker", "compose", "-f", "../../products/sns/compose.yaml", "--profile", "web"]
SETS = {"api": ["api"], "web": ["web"], "db": ["db"], "all": ["db", "api", "web"]}

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a): return None
opener = urllib.request.build_opener(NoRedirect)

def probe(out):
    t = time.time()
    try:
        r = opener.open(urllib.request.Request("http://localhost:8100/", headers={"Cookie": COOKIE}), timeout=5)
        kind = "ok" if "の投稿".encode() in r.read() else "200 だが投稿なし"
    except urllib.error.HTTPError as e:
        kind = str(e.code)
    except Exception as e:
        kind = type(e).__name__
    out.append((t, kind))

def run(name):
    out, stop, threads = [], threading.Event(), []
    def loop():
        while not stop.is_set():
            th = threading.Thread(target=probe, args=(out,)); th.start(); threads.append(th); time.sleep(0.1)
    lp = threading.Thread(target=loop); lp.start()
    time.sleep(3)
    t0 = time.time()
    if name.startswith("crash-"):  # 同じ PID 空間から PID 1 に SIGQUIT（api・db）。異常終了させ、restart: on-failure で戻るまで
        c = name[6:]
        p = subprocess.run(["docker", "run", "--rm", f"--pid=container:sns-{c}-1", "alpine", "kill", "-QUIT", "1"], capture_output=True, text=True)
    else: p = subprocess.run(COMPOSE + ["up", "-d", "--no-deps" if name != "all" else "--no-build", "--force-recreate", *SETS[name]], capture_output=True, text=True)
    took = time.time() - t0
    if p.returncode: print(p.stderr[-800:])
    # 10 秒続けて通るまで待つ（最長 120 秒）
    while time.time() - t0 < 120:
        time.sleep(1)
        last = max([t for t, k in list(out) if k != "ok"], default=t0)
        if time.time() - max(last, t0 + took) > 10: break
    stop.set(); lp.join(); [t.join() for t in threads]
    out.sort()
    bad = [t for t, k in out if k != "ok"]
    if not bad: print(f"{name}\tcompose {took:.1f}s\t失敗なし（{len(out)} 回）", flush=True); return
    after = next((t for t, k in out if t > bad[-1]), time.time())
    kinds = dict(collections.Counter(k for _, k in out if k != "ok"))
    print(f"{name}\tcompose {took:.1f}s\t失敗の長さ {after - bad[0]:.1f}s（始まり {bad[0]-t0:+.1f}s）\t{len(bad)}/{len(out)} 回\t{kinds}", flush=True)

for n in sys.argv[2:]:
    run(n)
    time.sleep(3)

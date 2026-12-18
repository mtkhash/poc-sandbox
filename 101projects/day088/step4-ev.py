# day88 ステップ4: step3-collect.py が書いた出来事（1 行 1 件の JSON）を読む小さな道具
#   wait <ファイル> <app> <t0> <ev> [<key>=<値>] [秒]  … t0 より後に、条件に合う出来事が来るまで待ち、その JSON を出す（来なければ終了コード 1）
#   last <ファイル> <app> <t0> <ev>                  … t0 より後の、いちばん新しい出来事の JSON（なければ {}）
import json, sys, time

def events(path, app, t0, ev):
    out = []
    for l in open(path, encoding="utf-8"):
        try:
            e = json.loads(l)
        except ValueError:
            continue
        if e.get("app") == app and e.get("ev") == ev and e.get("t", 0) > t0:
            out.append(e)
    return out

cmd, path, app, t0, ev = sys.argv[1], sys.argv[2], sys.argv[3], float(sys.argv[4]), sys.argv[5]
if cmd == "wait":
    cond = None
    limit = 60.0
    for a in sys.argv[6:]:
        if "=" in a:
            cond = a.split("=", 1)
        else:
            limit = float(a)
    end = time.time() + limit
    while time.time() < end:
        for e in events(path, app, t0, ev):
            if cond is None or str(e.get(cond[0])) == cond[1]:
                print(json.dumps(e, ensure_ascii=False))
                sys.exit(0)
        time.sleep(0.05)
    sys.exit(1)
if cmd == "last":
    es = events(path, app, t0, ev)
    print(json.dumps(es[-1] if es else {}, ensure_ascii=False))

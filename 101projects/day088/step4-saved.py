# day88 ステップ4: SwiftUI の @SceneStorage の実体（Library/Saved Application State/<bundle>.savedState/<scene>/data.data）を読む。
# data.data は XML の plist で、中の CanvasRestorationUserActivityUserInfoDataKey が NSKeyedArchiver の bplist（文字列は UTF-16 で、
# そのまま grep しても見つからない）。キーと値の組（draft・topId）に戻して、ファイルの数・最新の更新時刻と一緒に 1 行で出す
import os, plistlib, sys, time
root = sys.argv[1]
if not os.path.isdir(root):
    print("なし"); sys.exit()
files, values = [], []
for dp, _, fs in os.walk(root):
    for f in fs:
        p = os.path.join(dp, f)
        files.append(os.path.getmtime(p))
        if f != "data.data" or "KnownSceneSessions" in dp:
            continue
        try:
            outer = plistlib.load(open(p, "rb"))
            inner = plistlib.loads(outer["CanvasRestorationUserActivityUserInfoDataKey"])
        except Exception:
            continue
        objs = inner["$objects"]
        top = objs[inner["$top"]["CanvasRestorationUserActivityUserInfoKey"].data]
        kv = {objs[k.data]: objs[v.data] for k, v in zip(top["NS.keys"], top["NS.objects"])}
        values.append((os.path.getmtime(p), kv.get("draft", ""), kv.get("topId", "")))
latest = time.strftime("%H:%M:%S", time.localtime(max(files))) if files else "-"
if values:
    m, d, t = max(values)
    print(f"{len(files)} ファイル・最新 {latest}・draft={d or '空'}・topId={t[:8] or '空'}")
else:
    print(f"{len(files)} ファイル・最新 {latest}・値なし")

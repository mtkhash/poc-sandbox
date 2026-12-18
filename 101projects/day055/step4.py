"""day55 ステップ4: EXIF（位置情報）と向き。元の写真と書き直した物を、macOS の ImageIO（OS の画像の部品）で読み比べる"""
import json, os, subprocess
from lib import IMG, complete, s3, upload

OUT = os.path.join(IMG, "_step4")
os.makedirs(OUT, exist_ok=True)


def props(path):
    """ImageIO が読んだ向き・GPS・寸法"""
    js = ('ObjC.import("ImageIO");var s=$.CGImageSourceCreateWithURL($.NSURL.fileURLWithPath("%s"),null);'
          'JSON.stringify(ObjC.deepUnwrap(ObjC.castRefToObject($.CGImageSourceCopyPropertiesAtIndex(s,0,null))))') % path
    p = json.loads(subprocess.run(["osascript", "-l", "JavaScript", "-e", js], capture_output=True, text=True).stdout)
    gps = p.get("{GPS}")
    return f"{p['PixelWidth']}×{p['PixelHeight']}、向き {p.get('Orientation', 'なし')}、GPS " + (f"{gps['Latitude']:.4f},{gps['Longitude']:.4f}" if gps else "なし")


def get(bucket, key, name):
    path = os.path.join(OUT, name)
    s3("get-object", "--bucket", bucket, "--key", key, path)
    return path


print("| 物 | 寸法・向き・GPS | EXIF の印 |")
print("|---|---|---|")
for name, ct in (("exif.jpg", "image/jpeg"), ("exif.png", "image/png")):
    data = open(os.path.join(IMG, name), "rb").read()
    u = upload(data, ct=ct)
    orig = get("sns-incoming", u["key"], "orig-" + name)
    print(f"| {name}（隔離の元） | {props(orig)} | {b'Exif' in data or b'eXIf' in data} |")
    s, b = complete(u)
    owner = u["key"].split("/")[0]
    ext = ".png" if b["contentType"] == "image/png" else ".jpg"
    for r in ("display", "thumb"):
        p = get("sns-media", f"{owner}/{u['id']}/{r}{ext}", f"{r}-{name}{ext}")
        d = open(p, "rb").read()
        print(f"| 　→ {r}{ext} | {props(p)} | {b'Exif' in d or b'eXIf' in d} |")

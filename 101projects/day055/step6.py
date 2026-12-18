"""day55 ステップ6: 見せ方（鍵アカウント）。投稿に付いた署名つきの GET の URL を確かめる。
引数 short で、api を MEDIA_URL_WINDOW=10s MEDIA_URL_TTL=15s で起動しておき、期限切れと BFF の作り置きを見る"""
import json, os, re, statistics, sys, time
from lib import IMG, call, complete, http, login, upload

small = open(os.path.join(IMG, "small.jpg"), "rb").read()
WEB = "http://localhost:8100"


def ready(token):
    u = upload(small, token=token)
    s, b = complete(u, token=token)
    assert s == 200, (s, b)
    return u["id"]


def img(url):
    s, raw, h = http("GET", url)
    h = {k.lower(): v for k, v in h.items()}  # RustFS はヘッダーの名前を小文字で返す
    return s, h.get("cache-control"), h.get("content-type"), len(raw)


if sys.argv[1:] == ["short"]:
    # 誰でも見られる人の投稿を、ログインしていない画面（BFF の作り置き、lib/public.ts）で読む
    tok = login("day55pub", "day55-public-password-xyz")
    s, p, _ = call("POST", "/posts", {"body": "day55 期限の確かめ", "mediaIds": [ready(tok)]}, tok)
    u = p["media"][0]["thumbUrl"]
    print("作った直後:", img(u)[0])
    time.sleep(20)
    print("20秒後（期限 15 秒）:", img(u)[0])

    def page_src():
        _, raw, _ = http("GET", f"{WEB}/u/day55pub")
        return [x.replace("&amp;", "&") for x in re.findall(r'<img src="([^"]+)"', raw.decode())]
    a = page_src()
    time.sleep(20)
    b = page_src()
    print(f"画面を 20 秒あけて2回: 同じ URL {a[:1] == b[:1]}、2回目の画像 {img(b[0])[0] if b else '画像なし'}")
    sys.exit()

def timeline_ms(token, n=200):
    ts = []
    for _ in range(n):
        t0 = time.perf_counter()
        s, b, raw = call("GET", "/timeline?limit=20", None, token)
        ts.append((time.perf_counter() - t0) * 1000)
    return statistics.median(ts), len(raw)


if sys.argv[1:] == ["timeline"]:  # 投稿はもう作ってある。api の CHECK_RESPONSES を変えて測り比べる
    a, la = timeline_ms(login("day55tl0", "day55-timeline0-password-xyz"))
    b, lb = timeline_ms(login("day55tl", "day55-timeline-password-xyz"))
    print(f"画像なし {a:.1f}ms・{la} バイト、4枚ずつ {b:.1f}ms・{lb} バイト")
    sys.exit()

alice = login("day55alice", "day55-alice-password-xyz")
bob = login("day55bob", "day55-bob-password-xyz")      # 承認されたフォロワー
eve = login("day55eve", "day55-eve-password-xyz")      # 承認されていない人
call("PATCH", "/me", {"isPrivate": True}, alice)
call("PUT", "/users/day55alice/follow", None, bob)
call("POST", "/me/follow-requests/day55bob", None, alice)

s, p, _ = call("POST", "/posts", {"body": "day55 鍵アカウントの画像", "mediaIds": [ready(alice)]}, alice)
m = p["media"][0]
print("| 試したこと | 結果 |")
print("|---|---|")
s, g, _ = call("GET", f"/posts/{p['id']}", None, bob)
print(f"| 承認された bob が投稿を読む | {s}、URL あり {bool(g['media'][0]['url'])} |")
print(f"| 　→ thumb を読む | {img(g['media'][0]['thumbUrl'])} |")
s, g2, _ = call("GET", f"/posts/{p['id']}", None, bob)
print(f"| 　→ もう一度読む | 同じ URL {g2['media'][0]['thumbUrl'] == g['media'][0]['thumbUrl']} |")
s, _, _ = call("GET", f"/posts/{p['id']}", None, eve)
print(f"| 承認されていない eve が投稿を読む | {s} |")
print(f"| eve が bob から URL をもらって読む | {img(g['media'][0]['thumbUrl'])[0]} |")
bare = m["thumbUrl"].split("?")[0]
print(f"| 署名を外した URL | {img(bare)[0]} |")
tampered = m["thumbUrl"].replace("thumb.jpg", "display.jpg")
print(f"| thumb の署名で display を読む | {img(tampered)[0]} |")
print(f"| URL の長さ | {len(m['thumbUrl'])} 文字 |")

# 署名の手間: 20 件 × 4 枚の投稿を並べたタイムラインと、画像なしの 20 件
withimg = login("day55tl", "day55-timeline-password-xyz")
for i in range(20):
    call("POST", "/posts", {"body": f"day55 画像4枚 {i}", "mediaIds": [ready(withimg) for _ in range(4)]}, withimg)
noimg = login("day55tl0", "day55-timeline0-password-xyz")
for i in range(20):
    call("POST", "/posts", {"body": f"day55 画像なし {i}"}, noimg)
a, la = timeline_ms(noimg)
b, lb = timeline_ms(withimg)
print(f"| タイムライン 20 件・画像なし | 中央値 {a:.1f}ms、{la} バイト |")
print(f"| タイムライン 20 件・4枚ずつ（URL 160 個） | 中央値 {b:.1f}ms、{lb} バイト |")

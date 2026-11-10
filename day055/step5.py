"""day55 ステップ5: 投稿に結ぶ・使われていない画像を消す。
api を UPLOAD_UNUSED_AFTER=5s UPLOAD_SWEEP_EVERY=2s で起動しておく（5秒より古い、どの投稿にも付いていない画像を、2秒ごとに消す）。
引数 fail で、ストレージを止めている間に投稿を消し、消し損ねた物が後で消えるかを見る"""
import os, subprocess, sys, threading, time
from lib import IMG, call, complete, login, s3, upload

SNS = os.path.join(os.path.dirname(os.path.abspath(__file__)), "../products/sns")
tok = login()
jpg = open(os.path.join(IMG, "photo.jpg"), "rb").read()


def sql(q):
    r = subprocess.run(["docker", "compose", "exec", "-T", "db", "sh", "-c", 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -tAc "$0"', q],
                       capture_output=True, text=True, cwd=SNS)
    return r.stdout.strip()


def state(u):
    return sql(f"SELECT state FROM uploads WHERE id = '{u['id']}'") or "行なし"


def stored(u):
    """sns-media に display・thumb が残っているか"""
    owner = u["key"].split("/")[0]
    return all(s3("head-object", "--bucket", "sns-media", "--key", f"{owner}/{u['id']}/{n}.jpg")[0] == 0 for n in ("display", "thumb"))


def ready(token=tok):
    u = upload(jpg, token=token)
    s, b = complete(u, token=token)
    assert s == 200, (s, b)
    return u


def create(ids, token=tok, body="day55 の画像つき"):
    return call("POST", "/posts", {"body": body, "mediaIds": ids}, token)


def wait_swept(u, limit=15):
    t0 = time.time()
    while time.time() - t0 < limit and state(u) != "行なし":
        time.sleep(0.5)
    return time.time() - t0


def sweep_log():
    out = subprocess.run(["docker", "compose", "logs", "api", "--since", "60s"], capture_output=True, text=True, cwd=SNS).stdout
    return [l.split("| ", 1)[1] for l in out.splitlines() if "unused media swept" in l or "消せませんでした" in l]


if sys.argv[1:] == ["fail"]:
    u = ready()
    s, p, _ = create([u["id"]])
    subprocess.run(["docker", "compose", "stop", "storage"], capture_output=True, cwd=SNS)
    call("DELETE", f"/posts/{p['id']}", None, tok)
    time.sleep(5)
    print("ストレージを止めて投稿を消し、5秒後: 行", state(u))
    subprocess.run(["docker", "compose", "start", "storage"], capture_output=True, cwd=SNS)
    took = wait_swept(u, 30)
    print(f"ストレージを戻すと: 行 {state(u)}・sns-media に残るか {stored(u)}（{took:.1f}秒）")
    print("api のログ:", *sweep_log()[-3:], sep="\n  ")
    sys.exit()

print("| 試したこと | 結果 |")
print("|---|---|")
a, b = ready(), ready()
s, p, _ = create([a["id"], b["id"]])
print(f"| 自分の ready の画像2枚を付けて投稿 | {s}、media {[(m['width'], m['height']) for m in p['media']]}、表の state {state(a)} |")
s, g, _ = call("GET", f"/posts/{p['id']}", None, tok)
print(f"| 　→ GET /posts/{{id}} | {s}、media の id が付けた順 {[m['id'] for m in g['media']] == [a['id'], b['id']]} |")

other = login("day55other", "day55-other-password-xyz")
o = ready(other)
s, e, _ = create([o["id"]])
print(f"| 他人の ready の画像 | {s} {e['errors'][0]['message']} |")
s, pu, _ = call("POST", "/uploads", {"contentType": "image/jpeg", "size": 100}, tok)
s, e, _ = create([pu["id"]])
print(f"| complete の前（pending） | {s} |")
s, e, _ = create(["019a1b2c-3d4e-7f00-8a1b-2c3d4e5f6a7b"])
print(f"| ない id | {s} |")
s, e, _ = create([a["id"]])
print(f"| もう付いている画像をもう一度 | {s} {e.get('detail')} |")
s, e, _ = create([ready()["id"] for _ in range(5)])
print(f"| 5枚 | {s} {e.get('errors')} |")

# 同じ画像を、2つの投稿で同時に付ける（10回）
results = []
for _ in range(10):
    c = ready()
    got = []
    ts = [threading.Thread(target=lambda: got.append(create([c["id"]])[0])) for _ in range(2)]
    [t.start() for t in ts]
    [t.join() for t in ts]
    results.append(tuple(sorted(got)))
dup = sql("SELECT count(*) FROM (SELECT upload_id FROM post_media GROUP BY upload_id HAVING count(*) > 1) t")
print(f"| 同じ画像を2つの投稿で同時に（10回） | {sorted(set(results))}、post_media で1枚が2つの投稿に付いた数 {dup} |")

# 消す: ① 投稿に付けなかった ② 投稿を消した ③ 付いている（消えてはいけない）
unused = ready()
c = ready()
s, kept, _ = create([c["id"]])
d = ready()
s, gone, _ = create([d["id"]])
call("DELETE", f"/posts/{gone['id']}", None, tok)
left = stored(d)  # 2秒ごとに回るので、表より先にストレージを見る
print(f"| 投稿を消した直後 | sns-media に残るか {left}、表の state {state(d)} |")
t1 = wait_swept(unused)
t2 = wait_swept(d)
print(f"| ① 付けなかった画像 | {t1:.1f}秒後に 表 {state(unused)}・sns-media {stored(unused)}・隔離 {s3('head-object', '--bucket', 'sns-incoming', '--key', unused['key'])[0] == 0} |")
print(f"| ② 消した投稿の画像 | {t2:.1f}秒後に 表 {state(d)}・sns-media {stored(d)} |")
time.sleep(6)
n = len(call("GET", f"/posts/{kept['id']}", None, tok)[1]["media"])
print(f"| ③ 投稿に付いている画像（10秒以上たった後） | 表 {state(c)}・sns-media {stored(c)}・投稿の media {n} 枚 |")
rc, _ = s3("delete-object", "--bucket", "sns-media", "--key", "no/such/key.jpg")
print(f"| ない物を S3 で消す | 終了コード {rc}（成功） |")
print("api のログ（消した数）:", *sweep_log()[-4:], sep="\n  ")

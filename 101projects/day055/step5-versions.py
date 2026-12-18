"""day55 ステップ5: 外向けの v2・v1 から、画像つきの投稿がどう見えるか（v1 は凍結した形のまま media を出さない）"""
from lib import call, complete, http, login, upload, IMG
import json, os

tok = login()
s, k, _ = call("POST", "/me/api-keys", {"name": "day55 版の確かめ", "scopes": ["read", "write"]}, tok)
key = k["secret"] if "secret" in k else k["key"]
u = upload(open(os.path.join(IMG, "photo.jpg"), "rb").read())
complete(u)
s, p, _ = call("POST", "/posts", {"body": "day55 版の確かめ", "mediaIds": [u["id"]]}, tok)
for v in ("v2", "v1"):
    s, raw, _ = http("GET", f"http://127.0.0.1:8101/{v}/posts/{p['id']}", None, {"Authorization": "Bearer " + key})
    b = json.loads(raw)
    print(f"{v}: {s}、キー {sorted(b)}、media {len(b['media']) if 'media' in b else 'なし'}")
s, raw, _ = http("POST", "http://127.0.0.1:8101/v1/posts", json.dumps({"body": "x", "mediaIds": [u["id"]]}).encode(),
                 {"Authorization": "Bearer " + key, "Content-Type": "application/json"})
print("v1 で mediaIds を送る:", s, json.loads(raw).get("errors"))
call("DELETE", f"/me/api-keys/{k['id']}", None, tok)

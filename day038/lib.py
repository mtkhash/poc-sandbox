"""day38 の実験で共通の道具。API（Go、8101）を呼び、TOTP のコードを作る（標準ライブラリだけ）"""
import base64, hashlib, hmac, json, struct, time, urllib.request, urllib.error

BASE = "http://127.0.0.1:8101"

def call(method, path, body=None, token=None, ip=None):
    h = {"Content-Type": "application/json"}
    if token: h["Authorization"] = "Bearer " + token
    if ip: h["X-Client-IP"] = ip
    req = urllib.request.Request(BASE + path, method=method, headers=h, data=json.dumps(body).encode() if body is not None else None)
    try:
        r = urllib.request.urlopen(req)
        raw = r.read()
        return r.status, (json.loads(raw) if raw else None), dict(r.headers)
    except urllib.error.HTTPError as e:
        raw = e.read()
        return e.code, (json.loads(raw) if raw else None), dict(e.headers)

def totp(b32, at=None, step=30):
    key = base64.b32decode(b32 + "=" * (-len(b32) % 8))
    n = int((time.time() if at is None else at) // step)
    sum_ = hmac.new(key, struct.pack(">Q", n), hashlib.sha1).digest()
    off = sum_[-1] & 15
    return "%06d" % ((struct.unpack(">I", sum_[off:off + 4])[0] & 0x7FFFFFFF) % 1_000_000)

def wait_next_window():
    """同じ窓のコードは使えないので、次の窓まで待つ"""
    time.sleep(30 - time.time() % 30 + 0.5)

def register(name, pw):
    s, b, _ = call("POST", "/users", {"name": name, "displayName": name, "password": pw})
    assert s in (201, 409), (s, b)
    s, b, _ = call("POST", "/tokens", {"name": name, "password": pw})
    return s, b

"""day55 の実験で共通の道具（標準ライブラリだけ）。API（Go、8101）を呼び、署名付きの送り先へ PUT・POST する"""
import json, os, subprocess, time, urllib.request, urllib.error, uuid

BASE = "http://127.0.0.1:8101"


def http(method, url, data=None, headers=None):
    req = urllib.request.Request(url, method=method, data=data, headers=headers or {})
    try:
        r = urllib.request.urlopen(req)
        return r.status, r.read(), dict(r.headers)
    except urllib.error.HTTPError as e:
        return e.code, e.read(), dict(e.headers)
    except urllib.error.URLError as e:
        return "切断", str(e.reason).encode(), {}


def call(method, path, body=None, token=None):
    h = {"Content-Type": "application/json"}
    if token:
        h["Authorization"] = "Bearer " + token
    s, raw, hd = http(method, BASE + path, json.dumps(body).encode() if body is not None else None, h)
    return s, (json.loads(raw) if raw else None), raw


def login(name="day55user", pw="day55-upload-password-xyz"):
    call("POST", "/users", {"name": name, "displayName": name, "password": pw})
    s, b, _ = call("POST", "/tokens", {"name": name, "password": pw})
    assert s == 200, (s, b)
    return b["accessToken"]


def put(signed, body, **override):
    h = dict(signed.get("headers") or {})
    h.update(override)
    return http("PUT", signed["url"], body, h)


def post(signed, body, content_type=None, filename="a.jpg"):
    """フォームの POST（multipart）。署名の値を並べ、最後に file を置く"""
    b = "----day55" + uuid.uuid4().hex
    fields = dict(signed["fields"])
    if content_type is not None:
        fields["Content-Type"] = content_type
    parts = []
    for k, v in fields.items():
        parts.append(f'--{b}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode())
    parts.append(f'--{b}\r\nContent-Disposition: form-data; name="file"; filename="{filename}"\r\nContent-Type: {fields["Content-Type"]}\r\n\r\n'.encode() + body + b"\r\n")
    parts.append(f"--{b}--\r\n".encode())
    return http("POST", signed["url"], b"".join(parts), {"Content-Type": "multipart/form-data; boundary=" + b})


def code(raw):
    """S3 のエラーの XML から <Code> を取り出す"""
    t = raw.decode(errors="replace")
    i = t.find("<Code>")
    return t[i + 6:t.find("</Code>")] if i >= 0 else t[:60]


# ---- ステップ2から: 置く・確かめる・公開の置き場所から読む ----
HERE = os.path.dirname(os.path.abspath(__file__))
IMG = os.path.join(HERE, "makeimg", "out")
ENV = {**os.environ, "AWS_ACCESS_KEY_ID": "local-only-storage-key", "AWS_SECRET_ACCESS_KEY": "local-only-storage-secret-sns", "AWS_DEFAULT_REGION": "us-east-1"}


def s3(*args):
    r = subprocess.run(["aws", "--endpoint-url", "http://localhost:9100", "s3api", *args], capture_output=True, text=True, env=ENV)
    return r.returncode, r.stdout


def media_bytes(key):
    path = os.path.join(HERE, "makeimg", "out", "_got")
    s3("get-object", "--bucket", "sns-media", "--key", key, path)
    with open(path, "rb") as f:
        return f.read()


def upload(body, ct="image/jpeg", how="put", token=None):
    token = token or login()
    s, u, _ = call("POST", "/uploads", {"contentType": ct, "size": len(body)}, token)
    assert s == 201, (s, u)
    s, raw, _ = put(u["put"], body) if how == "put" else post(u["post"], body)
    assert s in (200, 204), (s, raw)
    return u


def complete(u, token=None):
    token = token or login()
    s, b, _ = call("POST", f"/uploads/{u['id']}/complete", None, token)
    return s, b

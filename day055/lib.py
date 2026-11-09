"""day55 の実験で共通の道具（標準ライブラリだけ）。API（Go、8101）を呼び、署名付きの送り先へ PUT・POST する"""
import json, os, time, urllib.request, urllib.error, uuid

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

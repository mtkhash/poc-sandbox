"""ステップ5: API を直接たたいて、パスキーのログインの悪用を試す"""
import json, threading
from lib import *

s, b, _ = call("POST", "/passkeys/login/begin")
cid = b["challengeId"]; o = b["options"]
print("チャレンジ:", s, "rpId:", o["rpId"], "userVerification:", o["userVerification"], "allowCredentials:", o.get("allowCredentials"))
print("出鱈目な署名:", call("POST", "/passkeys/login/finish", {"challengeId": cid, "credential": {"id": "x", "rawId": "x", "type": "public-key", "response": {}}})[0])
print("同じチャレンジをもう一度（失敗しても消える）:", call("POST", "/passkeys/login/finish", {"challengeId": cid, "credential": {}})[:2])
print("知らないチャレンジ:", call("POST", "/passkeys/login/finish", {"challengeId": "00000000-0000-4000-8000-000000000000", "credential": {}})[0])
print("ログイン前に登録の API:", call("POST", "/me/passkeys/begin", {"password": "x" * 16})[0])

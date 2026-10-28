"""ステップ2: TOTP を有効にして、ログインの 2 段目を通す。使う前後の応答を表にする"""
import sys, time
from lib import *

name = "mfa" + str(int(time.time()))[-6:]
pw = "the lantern keeper counts nine stars"
s, tok = register(name, pw)
print("登録直後のログイン:", s, list(tok))
access = tok["accessToken"]

print("\n-- 状態")
print(call("GET", "/me/totp", token=access)[:2])
print("-- パスワードが違う")
print(call("POST", "/me/totp", {"password": "x" * 16}, token=access)[:2])
print("-- 秘密を作る")
s, setup, _ = call("POST", "/me/totp", {"password": pw}, token=access)
print(s, setup["otpauthUrl"])
secret = setup["secret"]
print("-- 違うコードで有効にしようとする")
print(call("POST", "/me/totp/confirm", {"code": "000000"}, token=access)[:2])
print("-- 正しいコードで有効にする")
s, b, _ = call("POST", "/me/totp/confirm", {"code": totp(secret)}, token=access)
print(s, "回復コード", len(b["recoveryCodes"]), "個 例:", b["recoveryCodes"][0])
recovery = b["recoveryCodes"]
print(call("GET", "/me/totp", token=access)[:2])
print("-- すでに有効なので作り直せない")
print(call("POST", "/me/totp", {"password": pw}, token=access)[:2])

print("\n-- ログイン（パスワードだけ）")
s, ch, _ = call("POST", "/tokens", {"name": name, "password": pw})
print(s, {k: (v[:20] + "…" if isinstance(v, str) else v) for k, v in ch.items()})
ticket = ch["mfaToken"]
print("-- 切符をアクセストークンとして使う")
print(call("GET", "/me/totp", token=ticket)[:2])
print("-- 確認に使った窓のコードはログインで使えない")
print(call("POST", "/tokens/mfa", {"mfaToken": ticket, "code": totp(secret)})[:2])
wait_next_window()
print("-- 次の窓のコード")
s, b, _ = call("POST", "/tokens/mfa", {"mfaToken": ticket, "code": totp(secret)})
print(s, list(b))
print("-- 同じコードをもう一度")
print(call("POST", "/tokens/mfa", {"mfaToken": ticket, "code": totp(secret)})[:2])
print("-- 回復コード（1 回目・2 回目）")
print(call("POST", "/tokens/mfa", {"mfaToken": ticket, "code": recovery[0]})[0], call("POST", "/tokens/mfa", {"mfaToken": ticket, "code": recovery[0]})[:2])
s, tok2, _ = call("POST", "/tokens/mfa", {"mfaToken": ticket, "code": recovery[1].upper()})
print("大文字:", s)
print(call("GET", "/me/totp", token=tok2["accessToken"])[:2])
print("-- 外す（コードが違う→両方正しい）")
print(call("POST", "/me/totp/disable", {"password": pw, "code": "111111"}, token=tok2["accessToken"])[:2])
print(call("POST", "/me/totp/disable", {"password": pw, "code": recovery[2]}, token=tok2["accessToken"])[0])
print(call("POST", "/tokens", {"name": name, "password": pw})[0], "← 外した後は、パスワードだけで入れる")

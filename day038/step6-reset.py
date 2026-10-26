"""ステップ6: メールでのパスワードのリセットは、2 段階認証を外さない。
メールが乗っ取られても（リセットのリンクを取られても）、パスワードは変えられるが、コードがなければ入れない。
一方で、認証アプリを失い回復コードもない人は、メールだけでは入れなくなる（取り戻す道は、この SNS にはまだない）"""
import json, re, time, urllib.parse, urllib.request
from lib import *

MAIL = "http://127.0.0.1:8025/api/v1"
run = str(int(time.time()))[-6:]
name, email = f"rs{run}", f"rs{run}@example.test"
pw, pw2 = "the lantern keeper counts nine stars", "a brand new passphrase for the ferry"

def mail_link(to, subject, pattern):
    for _ in range(40):
        time.sleep(0.25)
        q = urllib.parse.quote(f'to:{to} subject:"{subject}"')
        msgs = json.load(urllib.request.urlopen(f"{MAIL}/search?query={q}&limit=1")).get("messages") or []
        if msgs:
            text = json.load(urllib.request.urlopen(f"{MAIL}/message/{msgs[0]['ID']}"))["Text"]
            return re.search(pattern, text).group(1)
    raise SystemExit("メールが届かない: " + subject)

s, b, _ = call("POST", "/users", {"name": name, "displayName": name, "password": pw, "email": email})
tok = call("POST", "/tokens", {"name": name, "password": pw})[1]["accessToken"]
# メールを確かめる
print("メールの確認:", call("POST", "/email-verifications/confirm", {"token": mail_link(email, "メールの確認", r"token=(\S+)")}, token=tok)[0])
# TOTP を有効にする
setup = call("POST", "/me/totp", {"password": pw}, token=tok)[1]
call("POST", "/me/totp/confirm", {"code": totp(setup["secret"])}, token=tok)
print("TOTP:", call("GET", "/me/totp", token=tok)[1])

# メールからリセット
print("リセットを頼む:", call("POST", "/password-resets", {"email": email})[0])
rt = mail_link(email, "パスワードのリセット", r"token=(\S+)")
print("パスワードを替える:", call("POST", "/password-resets/confirm", {"token": rt, "password": pw2})[0])
s, ch, _ = call("POST", "/tokens", {"name": name, "password": pw2})
print("新しいパスワードでログイン →", s, "（202 = まだコードが要る）")
print("TOTP の状態（リセットの後も）:", call("GET", "/me/totp", token=tok)[:2], "← 古いトークンはリセットで止まる")
wait_next_window()
print("コードを足すと:", call("POST", "/tokens/mfa", {"mfaToken": ch["mfaToken"], "code": totp(setup["secret"])})[0])

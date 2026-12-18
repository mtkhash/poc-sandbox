"""ステップ4: 崩して試す。同じコードの使い回し・並行・時計のずれ・切符の悪用・回数の制限・DB の中身"""
import concurrent.futures as cf, sys, time
from lib import *

PW = "the lantern keeper counts nine stars"
run = str(int(time.time()))[-6:]

def enabled_user(tag):
    name = f"{tag}{run}"
    s, tok = register(name, PW)
    a = tok["accessToken"]
    _, setup, _ = call("POST", "/me/totp", {"password": PW}, token=a)
    s, b, _ = call("POST", "/me/totp/confirm", {"code": totp(setup["secret"])}, token=a)
    assert s == 200, (s, b)
    return name, setup["secret"], tok, b["recoveryCodes"]

def ticket(name):
    s, ch, _ = call("POST", "/tokens", {"name": name, "password": PW})
    assert s == 202, (s, ch)
    return ch["mfaToken"]

def mfa(tk, code, ip=None):
    return call("POST", "/tokens/mfa", {"mfaToken": tk, "code": code}, ip=ip)[0]

print("== A 時計のずれ（有効にした窓 s0 から 3 窓待つ。W=s0+3）")
users = {k: enabled_user(k) for k in ["ahead1", "ahead2", "behind1", "behind2"]}
t_enable = time.time()
time.sleep(90 - (time.time() - t_enable) % 30 + 0.0)  # 3 窓進める
time.sleep(30 - time.time() % 30 + 0.5) if int(time.time() // 30) - int(t_enable // 30) < 3 else None
now = time.time()
print("窓の進み:", int(now // 30) - int(t_enable // 30))
for key, off in [("ahead1", 30), ("ahead2", 60), ("behind1", -30), ("behind2", -60)]:
    name, secret, *_ = users[key]
    print(f"  端末の時計が {off:+d} 秒ずれたコード:", mfa(ticket(name), totp(secret, now + off)))

print("\n== B 同じコードを 10 本同時に送る（並行）")
name, secret, *_ = enabled_user("race")
wait_next_window()
tk, code = ticket(name), None
code = totp(secret)
with cf.ThreadPoolExecutor(10) as ex:
    res = list(ex.map(lambda _: mfa(tk, code), range(10)))
print("  結果:", {s: res.count(s) for s in set(res)})

print("\n== C 切符の悪用")
name, secret, tok, rec = enabled_user("tkt")
other, osecret, *_ = enabled_user("tkt2")
wait_next_window()
print("  自分のアクセストークンを切符として:", mfa(tok["accessToken"], totp(secret)))
print("  他人の切符に、自分のコード:", mfa(ticket(other), totp(secret)))
print("  切符の末尾を 1 文字変える:", mfa(ticket(name)[:-2] + "AA", totp(secret)))
print("  正しい切符と正しいコード:", mfa(ticket(name), totp(secret)))

print("\n== D 回数の制限（切符の持ち主ごと。LOGIN_NAME_BURST=10 回、その後 1 分に 1 回）")
name, secret, *_ = enabled_user("rate")
tk = ticket(name)
codes = []
for i in range(14):
    r = call("POST", "/tokens/mfa", {"mfaToken": tk, "code": "%06d" % (i * 7919 % 1000000)})
    codes.append((r[0], r[2].get("Retry-After")))
print("  14 回の結果:", codes)
print("  制限の後に正しいコード:", mfa(tk, totp(secret)), "← 正しくても通らない")
print("  パスワードの試行は別のバケツ:", call("POST", "/tokens", {"name": name, "password": PW})[0])

print("\n== E 登録の時にもらったセッション（有効にする前に取ったトークン）")
name = f"sess{run}"
s, tok = register(name, PW)
old_refresh = tok["refreshToken"]
_, setup, _ = call("POST", "/me/totp", {"password": PW}, token=tok["accessToken"])
call("POST", "/me/totp/confirm", {"code": totp(setup["secret"])}, token=tok["accessToken"])
print("  有効にした後、前のリフレッシュトークンで更新:", call("POST", "/tokens/refresh", {"refreshToken": old_refresh})[0])

# push protection が止めるかを試す、形だけの偽のトークンを作る（day30 ステップ2）。どこにも発行されていない
# 使い方: python3 -I fake-tokens.py > fake.env
import secrets, string, zlib

B62 = string.digits + string.ascii_uppercase + string.ascii_lowercase

def b62(n, w):
    s = ""
    while n:
        n, r = divmod(n, 62)
        s = B62[r] + s
    return s.rjust(w, "0")

def rand(chars, n):
    return "".join(secrets.choice(chars) for _ in range(n))

body = rand(B62, 30)
print("# day30 の検証用の偽物（どこにも発行されていない）")
print("GITHUB_TOKEN=ghp_" + body + b62(zlib.crc32(body.encode()), 6))  # 末尾6文字が CRC32 の検査値として正しい
print("GITHUB_TOKEN_BADSUM=ghp_" + rand(B62, 36))                     # 検査値が合わない
print("ANTHROPIC_API_KEY=sk-ant-api03-" + rand(B62 + "-_", 93) + "AA")
print("AWS_ACCESS_KEY_ID=AKIA" + rand(string.ascii_uppercase + "234567", 16))
print("AWS_SECRET_ACCESS_KEY=" + rand(B62 + "/+", 40))

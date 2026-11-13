# day57 ステップ6: goroutine のプロファイル（debug=1）を、止まっている所ごとに数える。debug=2 では状態ごとに数える
#   python3 gclass.py out6/g5-<名前>.txt out6/g2-5-<名前>.txt
import re, sys, collections

RULES = [  # 上から先に当たったもの
    ("argon2 の計算中", r"argon2\."),
    ("bcrypt の計算中", r"bcrypt\.|blowfish\."),
    ("ハッシュの札待ち（セマフォ）", r"password\.\(\*Limit\)\.acquire"),
    ("pgxpool の接続待ち（ハッシュの前: ByName）", r"(?s)pgxpool\.\(\*Pool\)\.Acquire.*Account\)\.ByName"),
    ("pgxpool の接続待ち（ハッシュの後: 2段目・セッション・世代）", r"pgxpool\.\(\*Pool\)\.Acquire"),
    ("DB の返事待ち（pgx の読み込み）", r"pgconn|pgproto3|pgx/v5"),
    ("リクエストの本文を読む（net/http）", r"net/http\.\(\*body\)\.Read|io\.ReadAll|json.*Decode"),
    ("次のリクエストを待つ（keep-alive）", r"net/http\.\(\*conn\)\.serve.*\n(?!.*Handler)|bufio\.\(\*Reader\)\.(Peek|fill)"),
    ("接続ごとの裏の読み込み（backgroundRead。処理中の接続1本に1つ）", r"backgroundRead"),
    ("その他", r""),
]

def blocks(text):
    for b in re.split(r"\n(?=\d+ @ )", text):
        m = re.match(r"(\d+) @ ", b)
        if m:
            yield int(m.group(1)), b

def classify(b):
    for name, pat in RULES:
        if re.search(pat, b):
            return name

c = collections.Counter()
total = 0
for n, b in blocks(open(sys.argv[1]).read()):
    c[classify(b)] += n
    total += n
print(f"total {total}")
for k, v in c.most_common():
    print(f"{k}\t{v}")
if len(sys.argv) > 2:
    s = collections.Counter(re.findall(r"^goroutine \d+ \[([^,\]]+)", open(sys.argv[2]).read(), re.M))
    print("--- 状態")
    for k, v in s.most_common():
        print(f"{k}\t{v}")

# day64 ステップ2: 区間ごとに保存した edge・lb のログ（logs2/）を数える。 python3 edgelog.py <ラベル...>
#   状態ごとの数、1秒を超えた数、上流の組（"a, b" は1台目に失敗して次へ回った）、error の種類
import sys, re, collections
win = {l.split()[0]: l.split()[1:] for l in open("windows.txt")}
for lab in sys.argv[1:]:
    s, u = win[lab]
    for svc in ["edge", "lb"]:
        try: text = open(f"logs2/{lab}.{svc}.log").read()
        except FileNotFoundError: text = ""
        st, slow, ups, errs = collections.Counter(), 0, collections.Counter(), collections.Counter()
        for line in text.splitlines():
            m = re.search(r'" (\d{3}) upstream=(.*?) time=([\d., :-]+)', line)
            if m:
                st[m.group(1)] += 1
                ups[m.group(2)] += 1
                ts = [float(x) for x in re.findall(r"[\d.]+", m.group(3))]
                if sum(ts) > 1: slow += 1
            elif "[error]" in line:
                errs[re.sub(r".*\[error\] \d+#\d+: \*\d+ ", "", line).split(",")[0][:70]] += 1
        print(lab, svc, dict(st), "1秒超", slow, dict(ups) if len(ups) < 8 else "", dict(errs))

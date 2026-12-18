# day64 ステップ3: HAProxy のログから、止めてから DOWN までの秒・その間に api2 に振られた件数・失敗の状態・戻してから UP までの秒を出す
#   python3 ana.py logs3/*.log
import sys, re, datetime, collections
def ts(s):  # docker logs -t の時刻（UTC、ナノ秒）
    return datetime.datetime.fromisoformat(s[:26] + "+00:00").timestamp()
for p in sorted(sys.argv[1:]):
    base = p[:-4]
    stop = float(open(base + ".stop").read()); back = float(open(base + ".back").read())
    lines = open(p).read().splitlines()
    down = up = None; to_api2 = 0; codes = collections.Counter(); term = collections.Counter()
    for l in lines:  # 1回目: DOWN・UP の時刻
        if l[:2] != "20": continue
        t = ts(l.split(" ", 1)[0])
        if "go/api2 is DOWN" in l and down is None and t > stop: down = t
        if "go/api2 is UP" in l and t > back and up is None: up = t
    for l in lines:
        t = ts(l.split(" ", 1)[0]) if l[:2] == "20" else None
        if t is None: continue
        m = re.search(r' fe go/(\S+) \S+ (\d+) \d+ - - (\S{4}) ', l)
        if m:
            srv, code, flags = m.groups()
            if code not in ("200", "401"):
                codes[f"{code}@{srv}"] += 1; term[flags] += 1
            # 受け付けの時刻 [..] が stop〜DOWN の間で api2 に振られた件数
            acc = re.search(r'\[(\d+/\w+/\d+:\d+:\d+:\d+\.\d+)\]', l)
            if acc and srv == "api2" and down:
                a = datetime.datetime.strptime(acc.group(1), "%d/%b/%Y:%H:%M:%S.%f").replace(tzinfo=datetime.timezone.utc).timestamp()
                if stop <= a < down: to_api2 += 1
    print(f"{p.split('/')[-1]:38} down={'%.2f' % (down - stop) if down else '-':>6}s up={'%.2f' % (up - back) if up else '-':>6}s api2_before_down={to_api2:3} bad={dict(codes)} flags={dict(term)}")

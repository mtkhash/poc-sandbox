"""gremlins が壊さない「真偽の値だけの if」（if a.Private・if !canSee など）を1つずつ逆にし、core のテストが見つけるかを見る（day91 ステップ4）。

使い方: python3 step4-bool.py <複製した api のフォルダ>    # 元のコードには使わない
"""
import re
import subprocess
import sys
from pathlib import Path

API = Path(sys.argv[1]).resolve()
if (API / "../../../.git").exists():
    sys.exit("複製したフォルダを渡す")
CORE = API / "internal/social/internal/core"
IF = re.compile(r"^(\s*if (?:.*; )?)(.+)( \{)$")


def test(pkg):
    r = subprocess.run(["go", "test", "-count=1", "./" + str(pkg.relative_to(API))], cwd=API, capture_output=True, text=True)
    out = r.stdout + r.stderr
    if "build failed" in out or "setup failed" in out:
        return "ビルドできない"
    return "見つけた" if r.returncode else "見逃した"


def covered(pkg):
    prof = API / "cover.out"
    subprocess.run(["go", "test", "-count=1", f"-coverprofile={prof}", "./" + str(pkg.relative_to(API))], cwd=API, capture_output=True, check=True)
    spans = []
    for line in prof.read_text().splitlines()[1:]:
        m = re.match(r"(.+):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)", line)
        spans.append((Path(m[1]).name, int(m[2]), int(m[3]), int(m[4])))
    prof.unlink()
    return lambda name, n: any(f == name and a <= n <= b and c for f, a, b, c in spans)


count = {}
for pkg in sorted(p for p in CORE.iterdir() if list(p.glob("*_test.go"))):
    ran = covered(pkg)
    for f in sorted(pkg.glob("*.go")):
        if f.name.endswith("_test.go"):
            continue
        src = f.read_text()
        lines = src.split("\n")
        for i, line in enumerate(lines):
            m = IF.match(line)
            if not m or re.search(r"[=!<>]=|[<>]", m[2]):  # 比べる式を含むものは gremlins が受け持つ
                continue
            got = "通らない行"
            if ran(f.name, i + 1):
                f.write_text("\n".join(lines[:i] + [f"{m[1]}!({m[2]}){m[3]}"] + lines[i + 1:]))
                got = test(pkg)
                f.write_text(src)
            count[got] = count.get(got, 0) + 1
            print(f"{got}  {pkg.name}/{f.name}:{i + 1}  {line.strip()}", flush=True)
print(count)

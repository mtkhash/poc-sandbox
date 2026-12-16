"""day89 ステップ6: newHandler の middleware の順番を、隣どうし1組ずつ入れ替え、ビルド・Go のテスト・正しいリクエスト・守りを見る。
そのあと、B（別の package に移す時に公開する名前）と C（型で順番を表す。typed.py）を見る。使い捨ての PostgreSQL（:5493）を作って消す"""
import glob, pathlib, re, shutil, subprocess as sp, tempfile, time

here = pathlib.Path(__file__).parent.resolve()
sns = here.parent.parent / "products/sns"
NAME, URL = "day089-step6", "postgres://app:app@127.0.0.1:5493/sns"

def sh(*a, cwd=None, **kw):
    return sp.run(a, cwd=cwd, capture_output=True, text=True, **kw)

def withdb(*a, cwd=None):  # 接続先は、このコマンドにだけ付ける
    return sh("sh", "-c", 'TEST_DATABASE_URL="$0" exec "$@"', URL, *a, cwd=cwd)

EXT = "withSurface(prefix, identify(s.cfg, s.store, true, limiter.middleware(validator(spec, h))))"
INT = 'requireBFF(os.Getenv("BFF_AUTH"), []byte(os.Getenv("SERVICE_TOKEN_KEY")), withClientIP(os.Getenv("PROXY_SECRET"), identify(s.cfg, s.store, false, validator(spec, mux))))'
B, I = 'requireBFF(os.Getenv("BFF_AUTH"), []byte(os.Getenv("SERVICE_TOKEN_KEY")), ', 'withClientIP(os.Getenv("PROXY_SECRET"), '
VARIANTS = [
    ("今の順番", EXT, EXT),
    ("外: 入口の印 ↔ 誰か", EXT, "identify(s.cfg, s.store, true, withSurface(prefix, limiter.middleware(validator(spec, h))))"),
    ("外: 誰か ↔ 回数の制限", EXT, "withSurface(prefix, limiter.middleware(identify(s.cfg, s.store, true, validator(spec, h))))"),
    ("外: 回数の制限 ↔ 仕様の検証", EXT, "withSurface(prefix, identify(s.cfg, s.store, true, validator(spec, limiter.middleware(h))))"),
    ("内: BFF の証明 ↔ 相手の IP", INT, I + B + "identify(s.cfg, s.store, false, validator(spec, mux))))"),
    ("内: 相手の IP ↔ 誰か", INT, B + "identify(s.cfg, s.store, false, " + I + "validator(spec, mux))))"),
    ("内: 誰か ↔ 仕様の検証", INT, B + I + "validator(spec, identify(s.cfg, s.store, false, mux))))"),
    ("（参考・隣でない）内: BFF の証明を誰かの後ろへ", INT, I + "identify(s.cfg, s.store, false, " + B + "validator(spec, mux))))"),
]

def copy(d):
    d.mkdir()  # 型を入れる前の api（タグ day88）。今の main.go は C の形
    sp.run(f"git archive day88 api | tar x --strip-components=1 -C '{d}'", shell=True, cwd=sns, check=True)
    return d

def swap(d, old, new):
    p = d / "main.go"
    s = p.read_text()
    assert s.count(old) == 1, old
    p.write_text(s.replace(old, new))
    return lambda: p.write_text(s)

tmp = pathlib.Path(tempfile.mkdtemp())
try:
    sh("docker", "run", "-d", "--name", NAME, "-e", "POSTGRES_USER=app", "-e", "POSTGRES_PASSWORD=app", "-e", "POSTGRES_DB=sns", "-p", "127.0.0.1:5493:5432", "postgres:18-alpine", check=True)
    while sh("docker", "exec", NAME, "psql", "-h", "127.0.0.1", "-U", "app", "-d", "sns", "-c", "select 1").returncode:
        time.sleep(0.3)
    for f in sorted(glob.glob(str(sns / "db/migrations/*.sql"))):
        if "002_bff" not in f:
            sh("docker", "exec", "-i", NAME, "psql", "-U", "app", "-d", "sns", "-v", "ON_ERROR_STOP=1", "-q", input=open(f).read(), check=True)

    a, c = copy(tmp / "a"), copy(tmp / "c")
    r = sh("python3", str(here / "typed.py"), str(c)); assert r.returncode == 0, r.stderr
    assert not sh("gofmt", "-l", ".", cwd=c).stdout
    print("| 順番 | ビルド | Go のテスト（DB も） | API キー | OAuth | BFF から | 25回の429 | 不正な25回の429 | 範囲外 | 印なし | /v2 に JWT | BFF の証明なし | 同じIPの4回目・別のIP | C のビルド |")
    print("|" + "---|" * 14)
    for name, old, new in VARIANTS:
        undo = swap(a, old, new)
        b = sh("go", "build", "./...", cwd=a)
        t = withdb("go", "test", "./...", cwd=a)
        shutil.copy(here / "order_test.go", a)
        r = withdb("go", "test", "-count=1", "-run", "TestOrder$", "-v", ".", cwd=a)
        (a / "order_test.go").unlink()
        undo()
        m = re.search(r"RESULT \| (.*) \|", r.stdout)
        undo = swap(c, old, new)
        cb = sh("go", "build", "./...", cwd=c)
        if name == "今の順番":
            ct = withdb("go", "test", "./...", cwd=c); assert ct.returncode == 0, ct.stdout
            shutil.copy(here / "order_test.go", c)
            cr = withdb("go", "test", "-count=1", "-run", "TestOrder$", "-v", ".", cwd=c); (c / "order_test.go").unlink()
            typed = re.search(r"RESULT \| (.*) \|", cr.stdout)
        undo()
        err = "通る" if cb.returncode == 0 else "落ちる"
        print(f"| {name} | {'通る' if b.returncode == 0 else '落ちる'} | {'通る' if t.returncode == 0 else '落ちる'} | {m.group(1) if m else (r.stdout + r.stderr)[-1500:]} | {err} |", flush=True)
        if cb.returncode:
            print("  C:", re.search(r"main\.go:.*", cb.stderr).group(0), flush=True)
    print("\nC（今の順番）の結果:", typed.group(1) if typed else cr.stdout[-1500:])
    print("C の差分:", sh("git", "diff", "--no-index", "--shortstat", str(a), str(c)).stdout.strip())

    print("\nB: 関所のファイルを別の package に移す時")
    r = sh("go", "run", str(here / "names/main.go"), "auth", "apikeys", "gencache", "limits", "redislimit", "versions", "problem", "bffauth", cwd=a)
    print(r.stdout or r.stderr)
finally:
    sh("docker", "rm", "-f", NAME); shutil.rmtree(tmp)

"""day89 ステップ5: apikey を、口あり（今の形）と口なし（fold.py）で、行数・テストの時間・わざと壊した時に気づくかを比べる。
使い捨ての PostgreSQL（:5492）を作って消す"""
import glob, pathlib, re, shutil, statistics, subprocess as sp, tempfile, time

here = pathlib.Path(__file__).parent.resolve()
sns = here.parent.parent / "products/sns"
NAME, URL = "day089-step5", "postgres://app:app@127.0.0.1:5492/sns"
MOD = "sns-api/internal/account/internal/"

def sh(*a, cwd=None, **kw):
    return sp.run(a, cwd=cwd, capture_output=True, text=True, **kw)

def withdb(*a, cwd=None):  # 接続先は、このコマンドにだけ付ける
    return sh("sh", "-c", 'TEST_DATABASE_URL="$0" exec "$@"', URL, *a, cwd=cwd)

def lines(p):
    return len(p.read_text().splitlines())

def real_test(path, imp, service, scope="read"):
    path.write_text((here / "db_test.go.txt").read_text().replace("IMPORT", imp).replace("SERVICE", service).replace("SCOPE", scope))

tmp = pathlib.Path(tempfile.mkdtemp())
try:
    sh("docker", "run", "-d", "--name", NAME, "-e", "POSTGRES_USER=app", "-e", "POSTGRES_PASSWORD=app", "-e", "POSTGRES_DB=sns", "-p", "127.0.0.1:5492:5432", "postgres:18-alpine", check=True)
    while sh("docker", "exec", NAME, "psql", "-h", "127.0.0.1", "-U", "app", "-d", "sns", "-c", "select 1").returncode:
        time.sleep(0.3)
    for f in sorted(glob.glob(str(sns / "db/migrations/*.sql"))):
        if "002_bff" not in f:
            sh("docker", "exec", "-i", NAME, "psql", "-U", "app", "-d", "sns", "-v", "ON_ERROR_STOP=1", "-q", input=open(f).read(), check=True)

    port, fold = tmp / "port", tmp / "fold"
    for d in (port, fold):
        shutil.copytree(sns / "api", d)
    r = sh("python3", str(here / "fold.py"), str(fold)); assert r.returncode == 0, r.stderr
    P, F = port / "internal/account/internal", fold / "internal/account/internal"
    real_test(F / "apikey/apikey_test.go", MOD + "apikey", "&apikey.Service{Pool: p}")
    # 口ありのまま、相手だけ本物にしたテスト
    (P / "adapter/pg/apikeydb").mkdir()
    t = P / "adapter/pg/apikeydb/apikey_test.go"
    real_test(t, MOD + "core/apikey", "&apikey.Service{Keys: &pg.APIKey{Pool: p}}")
    t.write_text(t.read_text().replace('	"' + MOD + 'core/token"', '	"' + MOD + 'adapter/pg"\n	"' + MOD + 'core/token"'))
    for d in (port, fold):
        sh("gofmt", "-w", "internal/account", cwd=d)
        r = sh("go", "vet", "./...", cwd=d); assert r.returncode == 0, r.stderr
        r = withdb("go", "test", "-count=1", "./...", cwd=d); assert r.returncode == 0, r.stdout
    print("壊す前: 両方の形で、go vet と全部のテスト（DB も）が通る")

    print("\n| | 口あり | 口なし |\n|---|---|---|")
    print(f"| 本体の行 | {lines(P/'core/apikey/apikey.go')} + {lines(P/'adapter/pg/apikey.go')} | {lines(F/'apikey/apikey.go')} |")
    print(f"| テストの行 | {lines(P/'core/apikey/apikey_test.go')} | {lines(F/'apikey/apikey_test.go')} |")

    cols = {"口あり・偽物": (port, "./internal/account/internal/core/apikey"),
            "口あり・本物の DB": (port, "./internal/account/internal/adapter/pg/apikeydb"),
            "口なし・本物の DB": (fold, "./internal/account/internal/apikey")}
    print("\n| テスト | 1回の時間（20回の中央値） |\n|---|---|")
    for n, (d, pkg) in cols.items():
        b = tmp / "t.bin"
        r = sh("go", "test", "-c", "-o", str(b), pkg, cwd=d); assert r.returncode == 0, r.stderr
        ts = []
        for _ in range(20):
            s = time.perf_counter(); r = withdb(str(b)); ts.append(time.perf_counter() - s)
            assert r.returncode == 0, r.stdout
        print(f"| {n} | {statistics.median(ts)*1000:.0f}ms |")

    cp, sq, fo = P / "core/apikey/apikey.go", P / "adapter/pg/apikey.go", F / "apikey/apikey.go"
    muts = [  # 名前・口ありのファイル・元・壊した後（口なしも同じ文を置き換える）
        ("SQL: 一覧の持ち主の条件を消す", sq, "FROM api_keys WHERE user_id = $1", "FROM api_keys WHERE $1::uuid IS NOT NULL"),
        ("SQL: 取り消しの持ち主の条件を消す", sq, "WHERE id = $1 AND user_id = $2", "WHERE id = $1 AND $2::uuid IS NOT NULL"),
        ("SQL: 取り消し済みの条件を消す", sq, " AND k.revoked_at IS NULL", ""),
        ("SQL: 無いキーのエラーを替える", sq, "Owner{}, {q}ErrInvalid", "Owner{}, err"),
        ("Go: ハッシュせずに保存する", cp, "token.Hash(secret), scopes)", "[]byte(secret), scopes)"),
        ("Go: 範囲を並べ替えない", cp, "	slices.Sort(scopes)\n", ""),
    ]
    print("\n| 壊した所 | " + " | ".join(cols) + " | 今の SNS の全部のテスト（DB も） |\n|---|---|---|---|---|")
    total = [0] * 4
    for name, pf, old, new in muts:
        row = []
        for f, q, d in ((pf, "apikey.", port), (fo, "", fold)):
            s = f.read_text(); o = old.replace("{q}", q); assert s.count(o) == 1, (f, o, s.count(o))
            f.write_text(s.replace(o, new))
            b = sh("go", "build", "./...", cwd=d); assert b.returncode == 0, b.stderr
            for cd, pkg in cols.values():
                if cd == d:
                    r = withdb("go", "test", "-count=1", pkg, cwd=d)
                    row.append("気づく（" + ",".join(re.findall(r"^--- FAIL: (\w+)", r.stdout, re.M)) + "）" if r.returncode else "通る")
            if d is port:
                pk = [x for x in sh("go", "list", "./...", cwd=d).stdout.split() if not x.endswith("apikeydb")]
                r = withdb("go", "test", "-count=1", *pk, cwd=d)
                whole = "気づく（" + ",".join(re.findall(r"^FAIL\t(\S+)", r.stdout, re.M)) + "）" if r.returncode else "通る"
            f.write_text(s)
        row.append(whole)
        total = [a + x.startswith("気") for a, x in zip(total, row)]
        print(f"| {name} | " + " | ".join(row) + " |")
    print("| 気づいた数 | " + " | ".join(f"{x}/6" for x in total) + " |")

    # 今の偽物のテストが使っている値（posts:read）を、本物に入れる
    real_test(F / "apikey/apikey_test.go", MOD + "apikey", "&apikey.Service{Pool: p}", "posts:read")
    print("\n範囲を posts:read にした時:", re.findall(r"ERROR:.*", withdb("go", "test", "-count=1", cols["口なし・本物の DB"][1], cwd=fold).stdout))
    # 口なしを core の中に置いた時の archtest
    shutil.copytree(F / "apikey", F / "core/apikey")
    print("core に置いた時の archtest:", re.findall(r"core が uuid 以外.*", sh("go", "test", "-count=1", "./internal/archtest", cwd=fold).stdout))
finally:
    sh("docker", "rm", "-f", NAME); shutil.rmtree(tmp)

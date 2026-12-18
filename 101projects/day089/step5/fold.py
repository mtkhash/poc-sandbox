"""day89 ステップ5: SNS の api の複製（引数の場所）で、apikey の口（Keys）をなくし、Service が直接 SQL を呼ぶ形にする。
core は pgx を import できない決まり（archtest）なので、account/internal/apikey に移す"""
import pathlib, re, shutil, sys

api = pathlib.Path(sys.argv[1])
acc = api / "internal/account"
core, sql = acc / "internal/core/apikey/apikey.go", acc / "internal/adapter/pg/apikey.go"
c, s = core.read_text(), sql.read_text()

def func(name):  # pg のメソッドの本文
    return re.search(r"func \(a \*APIKey\) " + name + r"\(.*?\{\n(.*?)\n\}\n", s, re.S).group(1).replace("a.Pool", "s.Pool").replace("apikey.", "")

def sub(old, new):
    global c
    assert c.count(old) == 1, (c.count(old), old)
    c = c.replace(old, new)

head = ("// Service は、表（api_keys）を直接読み書きする。DB にはキーの SHA-256 と、一覧で見分けるための先頭だけを置く\ntype Service struct{ Pool *pgxpool.Pool }\n\n"
        + re.search(r"const apiKeyColumns.*?\n}\n", s, re.S).group(0).replace("apikey.", ""))
c, n = re.subn(r"// Keys は、表に対する口.*?\n}\n\ntype Service struct\{ Keys Keys \}\n", lambda _: head, c, flags=re.S)
assert n == 1
sub("	return s.Keys.List(ctx, me.ID)", re.sub(r"\buser\)", "me.ID)", func("List")))
sub("	k, err := s.Keys.Create(ctx, me.ID, name, secret[:len(Prefix)+8], token.Hash(secret), scopes)\n",
    func("Create").replace("user, name, prefix, hash, scopes)", "me.ID, name, secret[:len(Prefix)+8], token.Hash(secret), scopes)")
    .replace("return Key{}, err", 'return Key{}, "", err').replace("return pgx.Collect", "k, err := pgx.Collect") + "\n")
sub("	return s.Keys.Revoke(ctx, me.ID, id)", func("Revoke").replace("id, user)", "id, me.ID)"))
sub("	return s.Keys.Owner(ctx, token.Hash(raw))", func("Owner").replace("k.revoked_at IS NULL`, hash)", "k.revoked_at IS NULL`, token.Hash(raw))"))
sub('	"github.com/google/uuid"\n', '	"github.com/google/uuid"\n	"github.com/jackc/pgx/v5"\n	"github.com/jackc/pgx/v5/pgxpool"\n')

new = acc / "internal/apikey"
new.mkdir()
(new / "apikey.go").write_text(c)
shutil.rmtree(core.parent)
sql.unlink()
for f in (acc / "account.go", acc / "internal/adapter/httpapi/apikey.go"):
    f.write_text(f.read_text().replace("internal/core/apikey", "internal/apikey").replace("Keys: &pg.APIKey{Pool: pool}", "Pool: pool"))

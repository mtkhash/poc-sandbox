"""day89 ステップ6 の C: 「identify を通った後にだけ届く」を型（authed）で表す。引数は api の場所。main.go は変えない"""
import pathlib, sys

api = pathlib.Path(sys.argv[1])

def sub(file, *pairs):
    p = api / file
    s = p.read_text()
    for old, new in pairs:
        assert s.count(old) == 1, (file, s.count(old), old)
        s = s.replace(old, new)
    p.write_text(s)

a = (api / "auth.go").read_text()
i = a.index("func identify(")
j = a.index("\n}\n", i)
doc = a.rindex("\n\n", 0, i) + 2
f = a[i:j].replace("next http.Handler)", "next authed)").replace("next.ServeHTTP(", "next.h.ServeHTTP(")
typ = ("// authed は、identify の内側にだけ置けるハンドラー（day89 ステップ6）。「誰か」を ctx から読む関所（回数の制限・仕様の検証）がこれを返し、\n"
       "// 受け取れるのは identify だけなので、順番を間違えるとビルドが落ちる。http.Handler は満たさない（満たすと、identify なしで使えてしまう）\n"
       "type authed struct{ h http.Handler }\n\n")
(api / "auth.go").write_text(a[:doc] + typ + a[doc:i] + f + a[j:])

l = (api / "limits.go").read_text()
i = l.index("func (l *keyLimiter) middleware(")
j = l.index("\n}\n", i)
f = (l[i:j].replace("(next http.Handler) http.Handler", "(next authed) authed").replace("next.ServeHTTP(", "next.h.ServeHTTP(")
     .replace("return http.HandlerFunc(", "return authed{http.HandlerFunc("))
assert f.endswith("})")
(api / "limits.go").write_text(l[:i] + f + "}" + l[j:])
for p in api.glob("*.go"):
    s = p.read_text()
    if "func validator(" in s:
        sub(p.name, ("func validator(spec *openapi3.T, next http.Handler) http.Handler", "func validator(spec *openapi3.T, next http.Handler) authed"),
            ("	return middleware.OapiRequestValidatorWithOptions(", "	return authed{middleware.OapiRequestValidatorWithOptions("), ("	})(next)\n", "	})(next)}\n"))

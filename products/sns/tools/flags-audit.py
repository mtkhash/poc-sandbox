#!/usr/bin/env python3
"""フラグの棚卸し（day74 ステップ5）。flags/flags.json とコード（api・web・mcp）を突き合わせる。

  python3 products/sns/tools/flags-audit.py         # 問題があれば終了コード 1

出すもの:
  - 定義にないのにコードが聞いているフラグ（flagd は FLAG_NOT_FOUND を返し、コードの既定値になる）
  - 定義にあるのにコードが聞いていないフラグ（消し忘れ）
  - 全員が同じ値になるフラグ（targeting なし、または割合が 100/0）と、定義に入ってからの日数。片付けの候補
  - 定義の値とコードの既定値が食い違うフラグ。flagd が落ちて猶予（FLAGD_RETRY_GRACE_PERIOD、既定 10 秒）が過ぎた時や、
    定義を先に消した時に、全員がコードの既定値に戻る（ステップ5で、100% on の v2 が全員 v1 に戻った）
"""
import json
import re
import subprocess
import sys
from datetime import date
from pathlib import Path

SNS = Path(__file__).resolve().parent.parent
FLAGS = SNS / "flags" / "flags.json"
CODE_DIRS = [SNS / "api", SNS / "web" / "src", SNS / "mcp"]
# OpenFeature の SDK の呼び方: client.BooleanValue(ctx, "key", false, …)・getBooleanValue("key", false, …)、api の f.boolean(ctx, "key", false, id)
CALL = re.compile(r'(?:(?:Boolean|String|Int|Float|Object)Value(?:Details)?|\.boolean)\(\s*(?:ctx\s*,\s*)?"([\w.-]+)"\s*,\s*([^,]+),')


def code_uses():
    uses = {}
    for d in CODE_DIRS:
        for p in d.rglob("*"):
            if p.suffix not in (".go", ".ts", ".tsx") or "node_modules" in p.parts or p.name.endswith("_test.go"):
                continue
            for m in CALL.finditer(p.read_text(errors="ignore")):
                uses.setdefault(m.group(1), []).append((p.relative_to(SNS), m.group(2).strip()))
    return uses


def uniform_value(flag):
    """全員が同じ値になるなら、その変種の名前。割合などで分かれるなら None"""
    t = flag.get("targeting") or {}
    if not t:
        return flag["defaultVariant"]
    frac = t.get("fractional")
    if frac:
        live = [v for v, w in frac if w > 0]
        if len(live) == 1:
            return live[0]
    return None


def age_days(key):
    out = subprocess.run(["git", "log", "--format=%cs", "-S", f'"{key}"', "--", str(FLAGS)],
                         capture_output=True, text=True, cwd=SNS).stdout.split()
    return (date.today() - date.fromisoformat(out[-1])).days if out else None


def main():
    defs = json.loads(FLAGS.read_text())["flags"]
    uses = code_uses()
    problems = 0
    for key in sorted(set(uses) - set(defs)):
        problems += 1
        print(f"定義にない: {key}（{', '.join(str(p) for p, _ in uses[key])}）。コードの既定値で動く")
    for key in sorted(set(defs) - set(uses)):
        problems += 1
        print(f"コードが聞いていない: {key}。flags.json から消せる")
    for key in sorted(set(defs) & set(uses)):
        flag = defs[key]
        v = uniform_value(flag)
        if v is not None:
            age = age_days(key)
            print(f"全員 {v}: {key}（定義に入って {age if age is not None else '?'} 日）。片付けの候補")
            value = json.dumps(flag["variants"][v])
            for path, default in uses[key]:
                if default != value:
                    problems += 1
                    print(f"  既定値の食い違い: 定義は {value}、{path} の既定値は {default}。flagd に聞けないと全員 {default} に戻る")
    sys.exit(1 if problems else 0)


if __name__ == "__main__":
    main()

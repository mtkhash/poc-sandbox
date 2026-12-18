#!/bin/sh
# day93 ステップ4: SNS の依存のライセンスを、開発用も含めて全部数える
set -eu
cd "$(git rev-parse --show-toplevel)/101projects/products/sns"
python3 - web/package-lock.json <<'PY'
import json, sys, collections
d = json.load(open(sys.argv[1])); c = collections.Counter()
for k, v in d["packages"].items():
    if k: c[str(v.get("license"))] += 1
print("npm", sum(c.values()), c.most_common())
PY
# go install github.com/google/go-licenses/v2@latest。自分のパッケージは Unknown になる（LICENSE をモジュールの外のルートに置いたため）
for m in api mcp; do (cd $m && go-licenses report ./... 2>/dev/null | cut -d, -f3 | sort | uniq -c | sort -rn | sed "s/^/$m /"); done

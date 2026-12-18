#!/bin/sh
# day93 ステップ1: 除く設定なしで、全部の履歴を gitleaks と trufflehog で調べる。
# gitleaks は --gitleaks-ignore-path を渡しても作業ツリーの .gitleaksignore も読むので、設定ファイルのない mirror の clone で流す
set -eu
R=$(git rev-parse --show-toplevel)
W=${TMPDIR:-/tmp}/d93-step1; rm -rf "$W"; mkdir -p "$W"
printf '[extend]\nuseDefault = true\n' > "$W/plain.toml"
git clone -q --mirror "$R" "$W/bare"
(cd "$W/bare" && gitleaks git . --log-opts=--all --config "$W/plain.toml" --redact \
  --report-format json --report-path "$W/gitleaks.json" --no-banner) || true
# trufflehog は mirror（.git のない形）を読めないので、本物のリポジトリを読むだけで流す。見つけた接続文字列には実際に繋ぎに行く
trufflehog git "file://$R" --json --no-update --results=verified,unverified,unknown > "$W/trufflehog.json"
python3 - "$W" <<'PY'
import json, sys, collections
w = sys.argv[1]
g = json.load(open(f"{w}/gitleaks.json"))
t = [json.loads(l) for l in open(f"{w}/trufflehog.json")]
print("gitleaks", len(g), collections.Counter(x["RuleID"] for x in g))
print("trufflehog", len(t), collections.Counter((x["DetectorName"], x["Verified"]) for x in t))
PY

#!/usr/bin/env bash
# day90: 複製（sns90）への docker compose。compose 2.23 は !override に対応せず、重ねるとポートが足されるので、
# 組み上がった設定から、複製用に足した口（KEEP）だけを残して渡す
d="$(cd "$(dirname "$0")" && pwd)"
docker compose -p sns90 -f "$d/../../products/sns/compose.yaml" -f "$d/clone.yaml" --profile '*' config --format json |
  python3 -c '
import json, sys
KEEP = {"5490", "8190", "9190", "8180"}
c = json.load(sys.stdin)
for s in c["services"].values():
    s["ports"] = [p for p in s.get("ports", []) if p["published"] in KEEP]
json.dump(c, open(sys.argv[1], "w"))' "${TMPDIR:-/tmp}/sns90.json" || exit 1
chmod 600 "${TMPDIR:-/tmp}/sns90.json"
docker compose -p sns90 -f "${TMPDIR:-/tmp}/sns90.json" "$@"; rc=$?
rm -f "${TMPDIR:-/tmp}/sns90.json"; exit $rc

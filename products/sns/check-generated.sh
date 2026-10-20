#!/bin/sh
# 仕様（openapi.yaml）から Go と TS と外向けの最新の仕様（v2.yaml）を生成し直し、コミットされたものと違えば失敗する（生成のし忘れを CI で止める）
set -e
cd "$(dirname "$0")"
(cd api && go generate ./...)
(cd web && npm run -s gen:api >/dev/null)
git diff --exit-code -- api/oapi/oapi.gen.go api/oapi/v2.yaml web/src/lib/api/schema.d.ts
echo "生成したコードは仕様と一致しています"

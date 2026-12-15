#!/bin/sh
# day89 ステップ3。SNS の api を複製して race_test.go を差し込み、使い捨ての PostgreSQL（:5490）で流す
set -e
here=$(cd "$(dirname "$0")" && pwd); sns=$here/../../products/sns
work=$(mktemp -d); trap 'rm -rf "$work"; docker rm -f day089-step3 >/dev/null' EXIT
docker run -d --name day089-step3 -e POSTGRES_USER=app -e POSTGRES_PASSWORD=app -e POSTGRES_DB=sns -p 127.0.0.1:5490:5432 postgres:18-alpine >/dev/null
until docker exec day089-step3 psql -h 127.0.0.1 -U app -d sns -c 'select 1' >/dev/null 2>&1; do sleep 0.3; done
for f in $(ls "$sns"/db/migrations/*.sql | grep -v 002_bff); do docker exec -i day089-step3 psql -U app -d sns -v ON_ERROR_STOP=1 -q < "$f"; done
docker exec day089-step3 psql -U app -d sns -qc 'ALTER TABLE users ADD COLUMN version int NOT NULL DEFAULT 0'
# REF を渡すとその版（直す前は REF=day88）、なければ今のファイル
if [ -n "$REF" ]; then git -C "$sns" archive "$REF" api | tar x -C "$work"; else cp -R "$sns/api" "$work/api"; fi
cp "$here/race_test.go" "$work/api/internal/social/internal/adapter/pg/"
cd "$work/api"
TEST_DATABASE_URL="postgres://app:app@127.0.0.1:5490/sns?pool_max_conns=32" go test -count=1 -run 'TestRace|TestSpeed' -v ./internal/social/internal/adapter/pg | grep -E '^\||FAIL|ok|Error|race_test'

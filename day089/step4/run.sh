#!/bin/sh
# day89 ステップ4。SNS の api を複製して list_test.go を差し込み、使い捨ての PostgreSQL（:5491）で流す
set -e
here=$(cd "$(dirname "$0")" && pwd); sns=$here/../../products/sns
work=$(mktemp -d); trap 'rm -rf "$work"; docker rm -f day089-step4 >/dev/null' EXIT
docker run -d --name day089-step4 -e POSTGRES_USER=app -e POSTGRES_PASSWORD=app -e POSTGRES_DB=sns -p 127.0.0.1:5491:5432 postgres:18-alpine >/dev/null
until docker exec day089-step4 psql -h 127.0.0.1 -U app -d sns -c 'select 1' >/dev/null 2>&1; do sleep 0.3; done
for f in $(ls "$sns"/db/migrations/*.sql | grep -v 002_bff); do docker exec -i day089-step4 psql -U app -d sns -v ON_ERROR_STOP=1 -q < "$f"; done
docker exec day089-step4 psql -U app -d sns -qc 'ALTER TABLE posts ADD COLUMN like_count int NOT NULL DEFAULT 0'
cp -R "$sns/api" "$work/api"
cp "$here/list_test.go" "$work/api/internal/social/internal/adapter/pg/"
# C の読み方は、今の Timeline と postSelect の写しの、数える所だけを替えて作る（ほかの条件を揃えるため）
python3 - "$work/api/internal/social/internal/adapter/pg/post.go" <<'PY'
import re, sys
s = open(sys.argv[1]).read()
sel = re.search(r'const postSelect = `.*?`\n', s, re.S).group(0)
tl = re.search(r'func \(p \*Post\) Timeline\(.*?\n}\n', s, re.S).group(0)
count = '(SELECT count(*) FROM likes l WHERE l.post_id = p.id)'
assert count in sel
s += '\n' + sel.replace('postSelect', 'storedSelect').replace(count, 'p.like_count')
s += '\n' + tl.replace(' Timeline(', ' TimelineStored(').replace('postSelect', 'storedSelect')
open(sys.argv[1], 'w').write(s)
PY
cd "$work/api"
TEST_DATABASE_URL="postgres://app:app@127.0.0.1:5491/sns?pool_max_conns=32" go test -count=1 -run 'TestList|TestLike|TestDrift' -v ./internal/social/internal/adapter/pg | grep -E '^\||FAIL|ok|Error|list_test'

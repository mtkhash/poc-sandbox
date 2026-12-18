#!/usr/bin/env bash
# day90 ステップ4: 複製を空から作り、300 万件を入れてバックアップを取る。入れる間は WAL を保管しない（保管すると約 20GB になり、Docker のディスクが満杯になった）
set -eu
cd "$(dirname "$0")"
bash dc.sh --profile '*' down >/dev/null 2>&1
docker volume rm -f sns90_db-data sns90_storage-data sns90_archive >/dev/null
docker run --rm -v sns90_archive:/a postgres:18-alpine chown postgres:postgres /a
ARCHIVE_COMMAND=true bash dc.sh up -d --wait db api >/dev/null 2>&1
docker exec -i sns90-db-1 psql -q -v ON_ERROR_STOP=1 -U app -d sns < ../../day057/lab/seed.sql >/dev/null
docker exec -i sns90-db-1 psql -q -U app -d sns < seed-big.sql
ARCHIVE_TIMEOUT=60 bash dc.sh up -d --wait db api >/dev/null 2>&1
python3 check.py setup; python3 check.py 20
ARCHIVE_TIMEOUT=60 ./step4-backup.sh
df=$(docker run --rm alpine df -h / | tail -1); echo "$df"

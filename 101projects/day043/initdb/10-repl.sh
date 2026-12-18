#!/bin/bash
# レプリケーション用のユーザーと、standby からの接続の許可
set -e
psql -v ON_ERROR_STOP=1 -U postgres -c "CREATE ROLE repl REPLICATION LOGIN PASSWORD 'repl'"
echo "host replication repl all scram-sha-256" >> "$PGDATA/pg_hba.conf"

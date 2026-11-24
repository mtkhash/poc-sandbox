#!/bin/sh
# day64 ステップ5 の 2: 1リクエストで db に何回問い合わせたか。db で一時的に全部の文をログに出し（log_min_duration_statement=0）、
# 10回ずつ送って、execute の行をロール@DB ごとに数える。最後に設定を戻す。使い方: TOKEN_GEN_TTL=0|5s sh count.sh
cd "$(dirname "$0")"
SNS=../../../products/sns
psql_db() { docker compose -f $SNS/compose.yaml exec -T db psql -U app -d sns -tAc "$1" >/dev/null; }
(cd $SNS && TOKEN_GEN_TTL=${TOKEN_GEN_TTL:-0} docker compose up -d --no-deps --wait api >/dev/null 2>&1); sleep 1
tok=$(curl -s -X POST http://127.0.0.1:8101/tokens -H 'Content-Type: application/json' \
  -d '{"name":"spof64a","password":"spof-password-day64-river"}' | sed -E 's/.*"accessToken":"([^"]+)".*/\1/')
# 温める（作り置きの文・鍵の覚え）
go run ./http -token "$tok" -n 5 /timeline /users/spof64a/posts >/dev/null
psql_db "ALTER SYSTEM SET log_line_prefix = '%m [%p] %u@%d '"
psql_db "ALTER SYSTEM SET log_min_duration_statement = 0"
psql_db "SELECT pg_reload_conf()"
for path in /timeline /users/spof64a/posts; do
  sleep 1; since=$(date -u +%Y-%m-%dT%H:%M:%SZ); sleep 1
  go run ./http -token "$tok" -n 10 -label "ttl=${TOKEN_GEN_TTL:-0}" $path
  sleep 1
  echo "== $path（10回）"
  docker compose -f $SNS/compose.yaml logs --no-log-prefix --since "$since" db 2>&1 | grep -E 'duration: .* (execute|statement)' \
    | grep -v 'ALTER SYSTEM\|pg_reload_conf' | sed -E 's/.*\] ([^ ]+) LOG:  duration: [0-9.]+ ms  (execute [^:]*|statement): /\1 \t/' \
    | awk -F'\t' '{print $1 "\t" substr($2,1,90)}' | sort | uniq -c | sort -rn
done
psql_db "ALTER SYSTEM RESET log_min_duration_statement"
psql_db "ALTER SYSTEM RESET log_line_prefix"
psql_db "SELECT pg_reload_conf()"

#!/bin/bash
# day64 ステップ4 A: TOKEN_GEN_TTL を替えて api・api2 を作り直し、a.mjs の間に世代を引いた回数を数える。 ./a.sh <ttl> <回>
cd "$(dirname "$0")"; . ./env4.sh
export TOKEN_GEN_TTL=$1 TOKEN_GEN_STALE=0
SNS=../../../products/sns
(cd $SNS && docker compose up -d --wait --no-build api api2 >/dev/null 2>&1)
tok=$(curl -s -X POST localhost:8101/tokens -H 'Content-Type: application/json' -d '{"name":"spof64u30","password":"spof-password-day64-river"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["accessToken"])')
q="select coalesce(sum(calls),0) from pg_stat_statements where query like 'SELECT token_generation FROM users%'"
(cd $SNS && docker compose exec -T db psql -U app -d sns -qAt -c "select pg_stat_statements_reset()" >/dev/null)
r=$(node a.mjs "$tok")
n=$(cd $SNS && docker compose exec -T db psql -U app -d sns -qAt -c "$q")
echo "{\"ttl\":\"$1\",\"rep\":$2,\"gen_queries\":$n,\"load\":$r}"

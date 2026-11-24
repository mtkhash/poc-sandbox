#!/bin/sh
# day64 ステップ5 の 1: ha → 中継（delay64）→ primary にし、往復 0・1・50ms で synchronous_commit=on（50ms では local も）を2回ずつ
cd "$(dirname "$0")"
P="docker compose exec -T primary psql -U postgres -d lab -tAc"
H="docker compose exec -T ha psql -U postgres -tAc"
$H "ALTER SYSTEM SET primary_conninfo = 'host=delay64 port=5432 user=repl password=repl application_name=ha'" >/dev/null
for r in 1 2; do
  for d in 0ms 1ms 50ms; do
    sh delay.sh delay64 lab64_default primary:5432 $d 5465
    $H "SELECT pg_reload_conf()" >/dev/null   # 中継を立て直すと、ha はつなぎ直す
    until [ "$($P "select sync_state from pg_stat_replication where application_name='ha'")" = sync ]; do sleep 0.5; done
    echo "rtt $d: 直 $(go run ./ping postgres://postgres:lab@localhost:5463/lab) 中継 $(go run ./ping postgres://postgres:lab@localhost:5465/lab)"
    go run ./sync -level on -label "$d#$r"
    [ $d = 50ms ] && go run ./sync -level local -label "$d#$r"
  done
done

#!/usr/bin/env bash
# day63 ステップ4: PgBouncer（transaction モード・本物の接続 10 本）。① 同時 500 本、② 作り置きの文、③ SET の漏れ
cd "$(dirname "$0")"
P=(docker run --rm -v "$PWD/probe/probe-linux:/probe" --network container:day63-pg-1 alpine:3 /probe pgb)
B0="host=pgb0 port=6432 user=app password=app dbname=lab sslmode=disable"
B2="host=pgb200 port=6432 user=app password=app dbname=lab sslmode=disable"
for i in 1 2 3; do
  echo "--- $i"
  echo "① 直に 500        : $("${P[@]}" "host=127.0.0.1 user=app dbname=lab sslmode=disable" 500 none)"
  echo "① pgb200 に 500   : $("${P[@]}" "$B2" 500 none)"
  echo "② pgb0 作り置き   : $("${P[@]}" "$B0" 50 prep)"
  echo "② pgb200 作り置き : $("${P[@]}" "$B2" 50 prep)"
  echo "③ pgb200 SET の後 : $("${P[@]}" "$B2" 50 setleak)"
  docker compose restart pgb200 >/dev/null 2>&1; sleep 2   # ③ で漏れた設定を、本物の接続ごと捨てる
done

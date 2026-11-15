#!/bin/bash
# day59 ステップ5: CSP なし・直す前（strict-dynamic）・直した後で、/（Cookie 付き）と /login（なし）の速さを2回ずつ。記録は out5/load.txt
cd "$(dirname "$0")"
SNS=../../products/sns; C="$(cat cookie.txt)"; : > out5/load.txt
for cfg in "off|" "enforce|strict-dynamic" "enforce|"; do mode=${cfg%|*}; lab=${cfg#*|}
  (cd $SNS && LOGIN_IP_BURST=100000 LOGIN_NAME_BURST=100000 ANTHROPIC_API_KEY= CSP_MODE=$mode LAB_CSP=$lab CSP_REPORT_TO=0 docker compose --profile web up -d --wait --force-recreate web edge >/dev/null 2>&1)
  for i in 1 2 3; do curl -s -o /dev/null http://localhost:8100/login; curl -s -o /dev/null -H "Cookie: $C" http://localhost:8100/; done
  for r in 1 2; do
    for p in "/|$C" "/login|"; do u=${p%%|*}; ck=${p#*|}
      line=$(k6 run -q -e PATH_=$u -e COOKIE="$ck" step5-load.js 2>&1 | grep -E "http_req_duration\.|http_req_duration |http_reqs" | tr -s ' ' | tr '\n' ' ')
      echo "mode=$mode csp=${lab:-fixed} run=$r path=$u cookie=$([ -n "$ck" ] && echo y || echo n) $line" | tee -a out5/load.txt
    done
  done
done

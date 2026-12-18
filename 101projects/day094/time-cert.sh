#!/usr/bin/env bash
# day94 ステップ3: リポジトリに Custom domain を設定してから、HTTPS が正しい証明書で開けるまでを測る
# 使い方: time-cert.sh <owner/repo> <ドメイン>
set -uo pipefail
repo=$1 domain=$2
start=$(date +%s)
gh api -X PUT "repos/$repo/pages" -f cname="$domain" >/dev/null && echo "0s Custom domain を設定"
last=""
while :; do
  t=$(( $(date +%s) - start ))
  state=$(gh api "repos/$repo/pages" -q '.https_certificate.state // "none"' 2>/dev/null)
  # -s: 証明書を検証する（--insecure は付けない）。失敗すると 000
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$domain/")
  now="state=$state https=$code"
  [[ "$now" != "$last" ]] && echo "${t}s $now" && last=$now
  [[ "$code" == 200 ]] && break
  sleep 10
done
echo "HTTPS で開けるまで: ${t}s"

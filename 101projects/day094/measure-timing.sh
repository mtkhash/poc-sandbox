#!/usr/bin/env bash
# day94 ステップ4: 新しい接続で開いた時の内訳（DNS・TCP・TLS・待ち）を N 回測り、中央値を出す
# 使い方: measure-timing.sh <URL> [回数=10] [miss]
#   miss を付けると、毎回ちがうクエリを付けて CDN のキャッシュを外す
set -euo pipefail
url=$1 n=${2:-10} mode=${3:-}
tmp=$(mktemp)
for i in $(seq "$n"); do
  u=$url; [[ "$mode" == miss ]] && u="$url?nocache=$RANDOM$RANDOM"
  # curl を毎回起動するので、接続は毎回新しい（DNS は OS のキャッシュが効く）
  curl -s -o /dev/null -D - -w '%{time_namelookup} %{time_connect} %{time_appconnect} %{time_starttransfer}\n' "$u" \
    | awk 'tolower($1)=="x-cache:"{c=$2} /^[0-9.]+ [0-9.]+ [0-9.]+ [0-9.]+$/{printf "%.1f %.1f %.1f %.1f %s\n",$1*1000,($2-$1)*1000,($3-$2)*1000,($4-$3)*1000,c}' >>"$tmp"
  sleep 0.5
done
echo "DNS TCP TLS 待ち x-cache（ms）"; cat "$tmp"
for col in 1 2 3 4; do sort -n -k$col "$tmp" | awk -v c=$col '{a[NR]=$c} END{printf "%s ", (NR%2)?a[(NR+1)/2]:(a[NR/2]+a[NR/2+1])/2}'; done
echo "← 中央値"; rm "$tmp"

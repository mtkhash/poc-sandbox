#!/bin/sh
# day011 ステップ5-3: このディレクトリの *.json のプレースホルダー（ACCOUNT_ID など）を、
# ターミナルの変数で置き換えて /tmp/day11-aws/ に書き出す。アカウントIDやARNをリポジトリに書かないため。
# 使い方（5-3-1〜5-3-6 の変数を入れたターミナルで）: sh day011/aws/render.sh
set -eu
: "${ACCOUNT_ID:?}" "${AWS_REGION:?}" "${SUBNETS:?}" "${SG_TASK:?}" "${SECRET_ARN:?}"
out=/tmp/day11-aws
mkdir -p "$out"
# subnet-a,subnet-b → "subnet-a","subnet-b"（JSONの配列の中身）
subnet_list=$(echo "$SUBNETS" | sed 's/[^,][^,]*/"&"/g')
for f in "$(dirname "$0")"/*.json; do
  sed -e "s|ACCOUNT_ID|$ACCOUNT_ID|g" -e "s|AWS_REGION|$AWS_REGION|g" -e "s|SECRET_ARN|$SECRET_ARN|g" \
      -e "s|SG_TASK|$SG_TASK|g" -e "s|SUBNET_LIST|$subnet_list|g" "$f" > "$out/$(basename "$f")"
done
ls "$out"

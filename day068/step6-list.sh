#!/bin/sh
# day68 ステップ6: 自動（read・read,write）と手書きの道具の一覧と大きさ。
#   KEYFILE=<POST /me/api-keys の応答の JSON> BIN=<auto と hand のバイナリの置き場所> sh day068/step6-list.sh
set -eu
cd "$(dirname "$0")/.."
KEY=$(jq -r .key "$KEYFILE")
OUT=day068/out; mkdir -p $OUT
for sc in read read,write; do
  API_TOKEN=$KEY python3 -I day068/step6-rpc.py "$BIN/auto -spec products/sns/api/oapi/v2.yaml -base http://127.0.0.1:8101/v2 -scopes $sc 2>/dev/null" '[{"method":"tools/list"}]' > $OUT/step6-list-$sc.json
  echo "auto $sc: $(jq '.result.tools|length' $OUT/step6-list-$sc.json) bytes=$(jq -c .result.tools $OUT/step6-list-$sc.json | wc -c) $(jq -c '[.result.tools[].name]' $OUT/step6-list-$sc.json)"
done
SNS_API_KEY=$KEY python3 -I day068/step6-rpc.py "$BIN/hand 2>/dev/null" '[{"method":"tools/list"}]' > $OUT/step6-list-hand.json
echo "hand: $(jq '.result.tools|length' $OUT/step6-list-hand.json) bytes=$(jq -c .result.tools $OUT/step6-list-hand.json | wc -c) $(jq -c '[.result.tools[].name]' $OUT/step6-list-hand.json)"

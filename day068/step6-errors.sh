#!/bin/sh
# day68 ステップ6: 失敗の返し方を、手書きと自動で並べる（同じ read の API キー）。
#   KEYFILE=… BIN=… sh day068/step6-errors.sh
set -eu
cd "$(dirname "$0")/.."
KEY=$(jq -r .key "$KEYFILE")
AUTO="$BIN/auto -spec products/sns/api/oapi/v2.yaml -base http://127.0.0.1:8101/v2 -scopes read 2>/dev/null"
HAND="$BIN/hand 2>/dev/null"
call() { echo "{\"method\":\"tools/call\",\"params\":{\"name\":\"$1\",\"arguments\":$2}}"; }
NONE=00000000-0000-7000-8000-000000000000
# 手書き: 鍵アカウントの投稿一覧・ない投稿・limit=100・余計な引数
H="[$(call list_user_posts '{"name":"carol"}'),$(call get_post "{\"post_id\":\"$NONE\"}"),$(call get_timeline '{"limit":100}'),$(call get_me '{"x":1}')]"
A="[$(call listUserPosts '{"name":"carol"}'),$(call getPost "{\"postId\":\"$NONE\"}"),$(call getTimeline '{"limit":100}'),$(call getMe '{"x":1}')]"
echo "== 手書き"; SNS_API_KEY=$KEY python3 -I day068/step6-rpc.py "$HAND" "$H" | jq -c '{isError: .result.isError, text: .result.content[0].text, err: .error}'
echo "== 自動"; API_TOKEN=$KEY python3 -I day068/step6-rpc.py "$AUTO" "$A" | jq -c '{isError: .result.isError, text: .result.content[0].text, err: .error}'
# 429: 1つの接続で get_me を25回（手書き → 1秒以上あけて自動。バケツが戻るよう 6 秒待つ）
many() { n=0; s="["; while [ $n -lt 25 ]; do [ $n -gt 0 ] && s="$s,"; s="$s$(call $1 '{}')"; n=$((n+1)); done; echo "$s]"; }
sleep 6
echo "== 手書き 25回"; SNS_API_KEY=$KEY python3 -I day068/step6-rpc.py "$HAND" "$(many get_me)" | jq -r 'if .result.isError then "ERR " + .result.content[0].text else "ok" end' | sort | uniq -c
sleep 6
echo "== 自動 25回"; API_TOKEN=$KEY python3 -I day068/step6-rpc.py "$AUTO" "$(many getMe)" | jq -r 'if .result.isError then "ERR " + (.result.content[0].text|gsub("\n";" | ")) else "ok" end' | sort | uniq -c

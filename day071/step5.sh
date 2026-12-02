#!/bin/sh
# day71 ステップ5: board.proto の Post を A〜E のとおりに書き換えた写しを作り、今の版と buf breaking の3つの物差しで比べる
set -eu
cd "$(dirname "$0")/api"
W=$(mktemp -d)
variant() { # 名前 sed の式
  d=$W/$1; mkdir -p $d; cp -R buf.yaml buf.lock proto $d/
  sed -i '' "$2" $d/proto/board/v1/board.proto
}
# Post の中の行だけ書き換える（/^message Post {/,/^}/）
variant A '/^message Post {/,/^}/s/string author_name = 4;/string display_name = 4;/'
variant B '/^message Post {/,/^}/s/string title = 2;/string title = 8;/'
variant C '/^message Post {/,/^}/s/string body = 3;/string summary = 3;/'
variant D '/^message Post {/,/^}/s/int32 comment_count = 5;/int64 comment_count = 5;/'
variant E '/^message Post {/,/^}/s/google.protobuf.Timestamp update_time = 7;/google.protobuf.Timestamp update_time = 7;\
  bool pinned = 8;/'
variant R '/^message Post {/,/^}/s/string body = 3;/reserved 3;\
  reserved "body";/'
for v in A B C D E R; do
  for rule in WIRE WIRE_JSON FILE; do
    out=$(go tool buf breaking $W/$v --against . --config "{\"version\":\"v2\",\"modules\":[{\"path\":\"proto\"}],\"deps\":[\"buf.build/bufbuild/protovalidate\"],\"breaking\":{\"use\":[\"$rule\"]}}" 2>&1 || true)
    n=$(printf '%s' "$out" | grep -c . || true)
    echo "$v $rule: ${n}件 $(printf '%s' "$out" | sed 's/^[^:]*:[0-9]*:[0-9]*://' | tr '\n' ' ')"
  done
done
rm -rf $W

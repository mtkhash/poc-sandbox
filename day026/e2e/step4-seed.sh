#!/bin/bash
# day25 ステップ4: 10人（u01〜u10）が3件ずつ投稿し、carol が全員をフォローする
A=http://127.0.0.1:8101
j() { curl -s -H 'content-type: application/json' "$@"; }
TC=$(j -X POST $A/tokens -d '{"name":"carol","password":"carol-password-1"}' | jq -r .accessToken)
for i in $(seq -w 1 10); do
  u=u$i
  j -X POST $A/users -d "{\"name\":\"$u\",\"password\":\"$u-password-1\",\"displayName\":\"ユーザー$i\"}" >/dev/null
  T=$(j -X POST $A/tokens -d "{\"name\":\"$u\",\"password\":\"$u-password-1\"}" | jq -r .accessToken)
  for k in 1 2 3; do j -X POST $A/posts -H "authorization: Bearer $T" -d "{\"body\":\"$u の投稿 $k\"}" >/dev/null; done
  j -X PUT $A/users/$u/follow -H "authorization: Bearer $TC" >/dev/null
done
echo "carol のタイムラインの件数（20件まで）: $(j "$A/timeline?limit=20" -H "authorization: Bearer $TC" | jq '.items | length')"

#!/bin/bash
# day25 ステップ5: 作り置きの効き目と、BFF を通らない変更で古さが残るかを確かめる
# 前提: LAB_LOG=1 で api を起動（Go に届いたリクエストを数える）。BFF_REVALIDATE_URL を空にすると、Go は BFF に知らせない
cd "$(dirname "$0")/.."
A=http://127.0.0.1:8101
# Go に届いたリクエストの数（ログの行数）。時刻で区切ると、ホストと Docker の時計のずれで前の分まで入ったので、行数の差で数える
reqs() { docker compose logs api 2>/dev/null | grep -c ' INFO req '; }
anon() { curl -s localhost:8100/u/$1; }
# 画面の HTML から、見出し（表示名）・投稿の本文の数・鍵の案内があるかを取り出す
look() { local P; P=$(anon $1); printf '表示名「%s」/ 投稿 %s件 / 🔒 %s' "$(printf '%s' "$P" | grep -o '<h1>[^<]*' | head -1 | sed 's/<h1>//; s/ *$//')" "$(printf '%s' "$P" | grep -o '<p class="post-body">' | wc -l | tr -d ' ')" "$(printf '%s' "$P" | grep -c '<p class="card muted">🔒')"; }
tok() { curl -s -X POST $A/tokens -H 'content-type: application/json' -d "{\"name\":\"$1\",\"password\":\"$1-password-1\"}" | jq -r .accessToken; }

echo "== ログインしていない人が /u/alice を10回開く"
N0=$(reqs)
for i in $(seq 10); do curl -s -o /dev/null -w '%{time_total}\n' localhost:8100/u/alice; done | sort -n | awk '{a[NR]=$1} END {printf "  時間の中央値 %.1fms\n", a[int(NR/2)+1]*1000}'
echo "  Go に届いたリクエスト: $(( $(reqs) - N0 ))"
OUT=$(node e2e/make-session.mjs carol 3600); SID=$(printf '%s\n' "$OUT" | sed -n 1p)
docker compose exec -T db psql -U bff -d bff -Atc "$(printf '%s\n' "$OUT" | sed -n 2p)" >/dev/null
echo "== carol（ログイン中）が /u/alice を10回開く"
N0=$(reqs)
for i in $(seq 10); do curl -s -o /dev/null -w '%{time_total}\n' -H "cookie: sid=$SID" localhost:8100/u/alice; done | sort -n | awk '{a[NR]=$1} END {printf "  時間の中央値 %.1fms\n", a[int(NR/2)+1]*1000}'
echo "  Go に届いたリクエスト: $(( $(reqs) - N0 ))"

echo "== u01 が Go を直接呼んで、表示名を変えて鍵をかける（BFF を通らない）"
anon u01 >/dev/null
echo "  前: $(look u01)"
T=$(tok u01)
curl -s -o /dev/null -X PATCH $A/me -H "authorization: Bearer $T" -H 'content-type: application/json' -d '{"displayName":"ユーザー01（鍵）","isPrivate":true}'
N0=$(reqs)
for t in 1 10 11; do
  sleep $([ $t = 1 ] && echo 1 || ([ $t = 10 ] && echo 9 || echo 1))
  echo "  ${t}秒後: $(look u01)"
done
echo "  この間に BFF が Go に聞き直した回数: $(( $(reqs) - N0 ))"
echo "  Go で直接確かめると: $(curl -s -o /dev/null -w '%{http_code}' $A/users/u01/posts)"
curl -s -o /dev/null -X PATCH $A/me -H "authorization: Bearer $T" -H 'content-type: application/json' -d '{"displayName":"ユーザー01","isPrivate":false}'

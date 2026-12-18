#!/usr/bin/env bash
# day60: 1人の痕跡を、置き場所ごとに数える。  bash count.sh <名前> <利用者の id> [pg_dump のファイル]
# 結果は「置き場所<TAB>数」の行で出す
set -u
NAME=$1 UID_=$2 DUMP=${3:+$(cd "$(dirname "$3")" && pwd)/$(basename "$3")}
cd "$(dirname "$0")/../../products/sns"
psql() { docker compose exec -T db psql -U app -At "$@"; }

echo "== sns の表（id か名前で引ける行）"
psql -d sns <<SQL
SELECT 'users', count(*) FROM users WHERE id = '$UID_'
UNION ALL SELECT 'refresh_tokens', count(*) FROM refresh_tokens WHERE user_id = '$UID_'
UNION ALL SELECT 'api_keys', count(*) FROM api_keys WHERE user_id = '$UID_'
UNION ALL SELECT 'identities', count(*) FROM identities WHERE user_id = '$UID_'
UNION ALL SELECT 'password_resets', count(*) FROM password_resets WHERE user_id = '$UID_'
UNION ALL SELECT 'email_verifications', count(*) FROM email_verifications WHERE user_id = '$UID_'
UNION ALL SELECT 'totp+recovery', (SELECT count(*) FROM totp_credentials WHERE user_id = '$UID_') + (SELECT count(*) FROM recovery_codes WHERE user_id = '$UID_')
UNION ALL SELECT 'passkeys+challenges', (SELECT count(*) FROM passkeys WHERE user_id = '$UID_') + (SELECT count(*) FROM webauthn_challenges WHERE user_id = '$UID_')
UNION ALL SELECT 'follows', count(*) FROM follows WHERE '$UID_' IN (follower_id, followee_id)
UNION ALL SELECT 'posts', count(*) FROM posts WHERE author_id = '$UID_'
UNION ALL SELECT 'likes（した）', count(*) FROM likes WHERE user_id = '$UID_'
UNION ALL SELECT 'moderations', count(*) FROM moderations m JOIN posts p ON p.id = m.post_id WHERE p.author_id = '$UID_'
UNION ALL SELECT 'uploads', count(*) FROM uploads WHERE owner_id = '$UID_'
UNION ALL SELECT 'notifications（宛て）', count(*) FROM notifications WHERE user_id = '$UID_'
UNION ALL SELECT 'notifications（他人宛てに名前）', count(*) FROM notifications WHERE user_id <> '$UID_' AND data::text LIKE '%$NAME%';
SQL

echo "== bff の表"
psql -d bff -c "SELECT 'bff_sessions', count(*) FROM bff_sessions WHERE user_name = '$NAME'"

echo "== Redis（キーの名前・中身に名前か id）"
docker compose exec -T redis sh -c "redis-cli --scan | while read k; do t=\$(redis-cli type \"\$k\"); case \$t in string) v=\$(redis-cli get \"\$k\");; hash) v=\$(redis-cli hgetall \"\$k\");; *) v=;; esac; case \"\$k \$v\" in *$NAME*|*$UID_*) echo \"\$k\";; esac; done" | sed 's/^/  /'
printf 'redis\t%s\n' "$(docker compose exec -T redis sh -c "redis-cli --scan | while read k; do t=\$(redis-cli type \"\$k\"); case \$t in string) v=\$(redis-cli get \"\$k\");; hash) v=\$(redis-cli hgetall \"\$k\");; *) v=;; esac; case \"\$k \$v\" in *$NAME*|*$UID_*) echo x;; esac; done" | wc -l | tr -d ' ')"

echo "== RustFS（その人の画像の物）"
# 表が消えた後でも数えられるよう、upload の id は外から渡す（UPLOAD_ID）
docker compose exec -T storage sh -c "find /data -path '*sns-*' -type d" 2>/dev/null | grep -E "${UPLOAD_ID:-__none__}" | sed 's/^/  /'
printf 'storage（upload id を含む物）\t%s\n' "$(docker compose exec -T storage sh -c "find /data -path '*sns-*' -type d" 2>/dev/null | grep -E "${UPLOAD_ID:-__none__}" | grep -c -v '/part\|\.meta')"

echo "== Loki（ログの行に名前か id）"
for q in "$NAME" "$UID_"; do
  n=$(docker compose exec -T lgtm curl -sG localhost:3100/loki/api/v1/query_range --data-urlencode "query={service_name=~\".+\"} |= \"$q\"" --data-urlencode "since=24h" --data-urlencode "limit=5000" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(sum(len(s["values"]) for s in d["data"]["result"]))')
  printf 'loki（%s）\t%s\n' "$q" "$n"
done

echo "== Tempo（スパンの属性に名前か id）"
for q in "$NAME" "$UID_"; do
  n=$(curl -sG http://127.0.0.1:3200/api/search --data-urlencode "q={ span.url.path =~ \".*$q.*\" || span.url.full =~ \".*$q.*\" }" --data-urlencode "limit=1000" --data-urlencode "start=$(( $(date +%s) - 86400 ))" --data-urlencode "end=$(date +%s)" | python3 -c 'import json,sys; print(len(json.load(sys.stdin).get("traces",[])))')
  printf 'tempo（%s）\t%s\n' "$q" "$n"
done

echo "== コンテナの標準出力（docker logs）"
for s in api api2 web edge lb; do
  printf 'docker logs %s\t%s\n' "$s" "$(docker compose logs --no-log-prefix "$s" 2>/dev/null | grep -c -e "$NAME" -e "$UID_")"
done

if [ -n "$DUMP" ]; then
  echo "== バックアップ（pg_dump）"
  printf 'pg_dump の行\t%s\n' "$(grep -c -e "$NAME" -e "$UID_" "$DUMP")"
fi

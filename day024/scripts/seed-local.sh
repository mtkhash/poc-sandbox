#!/bin/sh
# 手元の Supabase（npx supabase start）に、テスト用の利用者2人と、1人目の進捗を入れる。
# 本物の進捗のデータ（クラウドの Supabase）には触れない。キーは手元の既定値（どの手元の環境でも同じ。秘密ではない）
set -eu
API=http://127.0.0.1:54321
SECRET=sb_secret_N7UND0UgjKTVK-Uodkm0Hg_xSvEMPvz
DB=supabase_db_day024

# 利用者は管理用の API で作る（メールの確認を済ませた状態で）。手元ではメールとパスワードでログインする
# （GitHub のログインは、手元の Supabase 用に OAuth App をもう1つ登録する必要があるので使わない）
for who in me other; do
  curl -sf -X POST "$API/auth/v1/admin/users" -H "apikey: $SECRET" -H "Authorization: Bearer $SECRET" \
    -H 'content-type: application/json' \
    -d "{\"email\":\"$who@example.test\",\"password\":\"local-$who-password\",\"email_confirm\":true}" > /dev/null \
    && echo "作った: $who@example.test" || echo "もうある: $who@example.test"
done

# 1人目（me）に、見本の JSON の進捗を入れる。保存していない日は行がない（画面が未着手で埋める。day13 と同じ）
python3 - app/public/example.101projects-progress.json <<'PY' | docker exec -i "$DB" psql -q -U postgres -d postgres
import json, sys
rows = [d for d in json.load(open(sys.argv[1])) if d["status"] != "not_started" or d["title"] or d["notes"]]
q = lambda s: "'" + s.replace("'", "''") + "'"
print("insert into public.days (user_id, day, title, status, notes) values")
print(",\n".join(f"((select id from auth.users where email = 'me@example.test'), {d['day']}, {q(d['title'])}, {q(d['status'])}, {q(d['notes'])})" for d in rows))
print("on conflict (user_id, day) do nothing;")
PY
docker exec "$DB" psql -U postgres -d postgres -tAc "select u.email, count(d.day) from auth.users u left join public.days d on d.user_id = u.id group by u.email order by u.email"

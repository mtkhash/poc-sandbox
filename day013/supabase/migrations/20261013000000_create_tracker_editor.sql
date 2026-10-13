-- ステップ7: Claudeが psql で days を書き換えるための専用のロール。
-- secret キー（service_role。RLSを無視し、管理用APIも使える）や postgres のパスワードは渡さず、
-- 「days の自分の行を読む・変える」だけを許す。
-- パスワードはこのファイルには書かず、SQL Editorで別に設定する（alter role tracker_editor password '...'）。
create role tracker_editor login noinherit connection limit 2;

-- 1段目: GRANT。days を読む・変えるだけ（作る・消す・TRUNCATE はできない。101行は既にある）。
grant usage on schema public to tracker_editor;
grant select, update on public.days to tracker_editor;

-- 2段目: RLS。tracker_editor には auth.uid() がない（JWTなしで直接つなぐ）ので、自分のユーザーIDを書く。
-- IDは秘密ではない。テストユーザーの行には触れない。
create policy "days: tracker_editor は自分の行を読む" on public.days
  for select to tracker_editor
  using (user_id = '0b78871c-dcfc-4b05-89d0-003a78006e36');

create policy "days: tracker_editor は自分の行を変える" on public.days
  for update to tracker_editor
  using (user_id = '0b78871c-dcfc-4b05-89d0-003a78006e36')
  with check (user_id = '0b78871c-dcfc-4b05-89d0-003a78006e36');

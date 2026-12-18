-- 掲示板の投稿。day18 の CREATE TABLE と同じ項目。検証は day19 の $jsonSchema に当たる CHECK 制約で DB にも置く
create table public.posts (
  id bigint generated always as identity primary key,
  name text not null check (char_length(name) between 1 and 30),   -- char_length は文字の数（絵文字も1）
  body text not null check (char_length(body) between 1 and 500),
  delete_key_hash text not null default '',   -- 空なら消せない投稿（day18 と同じ）
  created_at timestamptz not null default now()
);

-- RLS を有効にする。ポリシーを書かない操作は、GRANT があっても0行になる
alter table public.posts enable row level security;

-- 1段目（GRANT）: ログインしていない人（anon）には、読むことだけを、削除キーのハッシュを除いた列にだけ許す。
-- config.toml で auto_expose_new_tables = false にしたので、書かなければ何も許されない（day13 と同じ）
grant select (id, name, body, created_at) on public.posts to anon;

-- 2段目（RLS）: どの行も読める
create policy "anyone can read posts" on public.posts for select to anon using (true);

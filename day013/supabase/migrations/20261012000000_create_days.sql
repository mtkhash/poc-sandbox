-- day1トラッカーの1日分（1ユーザーにつき day 1〜101 の101行）。
-- date は day から計算できるので持たない（ステップ4で、day1のJSONの date のずれと合わせて決める）。
create table public.days (
  user_id uuid not null default auth.uid() references auth.users (id) on delete cascade,
  day smallint not null check (day between 1 and 101),
  title text not null default '',
  status text not null default 'not_started'
    check (status in ('not_started', 'in_progress', 'done', 'paused')),
  notes text not null default '',
  updated_at timestamptz not null default now(),
  primary key (user_id, day)
);

-- updated_at はクライアントに任せず、DBで付ける。
create function public.set_updated_at() returns trigger
language plpgsql
set search_path = ''
as $$
begin
  new.updated_at := now();
  return new;
end;
$$;

create trigger days_set_updated_at
  before update on public.days
  for each row execute function public.set_updated_at();

-- 1段目: GRANT（テーブル単位）。
-- 「Automatically expose new tables」をオフにしたので、何もしなければ anon / authenticated は触れない。
-- ログインした人（authenticated）にだけ、読む・作る・変えるを許す。101行は固定なので delete は許さない。
grant select, insert, update on public.days to authenticated;

-- 2段目: RLS（行単位）。自分の行だけ。
-- 「Enable automatic RLS」をオンにしたので自動でも有効になるが、このSQLだけで完結するように明示する。
alter table public.days enable row level security;

-- auth.uid() を (select ...) で包むと、行ごとではなく1回だけ評価される（Supabaseの推奨）。
create policy "days: 自分の行を読む" on public.days
  for select to authenticated
  using ((select auth.uid()) = user_id);

create policy "days: 自分の行を作る" on public.days
  for insert to authenticated
  with check ((select auth.uid()) = user_id);

-- using: どの行を変えられるか / with check: 変えた後の行が満たすべき条件（user_id を他人に書き換えさせない）
create policy "days: 自分の行を変える" on public.days
  for update to authenticated
  using ((select auth.uid()) = user_id)
  with check ((select auth.uid()) = user_id);

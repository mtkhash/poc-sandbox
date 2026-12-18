-- ステップ3の実験: RLSを外す・間違えると、何が見えるか（2026-10-12に実施）。
-- SQL Editorで1つずつ流す（複数のクエリを流しても、最後の結果しか表示されないため）。
-- SQL Editorの Role の切り替えで、postgres（RLSの対象外）と、authenticated（ユーザーを選ぶ）を行き来する。
-- Role の切り替えを使わない時は、同じRunの先頭に次の2行を付けても同じことができる
-- （Data APIがリクエストごとにしていることの再現。local の設定はそのRunの間だけ効く）。
--   set local role authenticated;
--   select set_config('request.jwt.claims', '{"sub":"<ユーザーのid>","role":"authenticated"}', true);

-- ===== 準備 =====
-- Authentication → Users → Add user → Create new user で test@example.com を作る（Auto Confirm User をオン）。
-- (Role: authenticated・test@example.com) user_id は書かず、DBの既定値（auth.uid()）に任せる。
-- 返ってきた user_id がテストユーザーのIDと一致すれば、なりすましが効いている。
insert into public.days (day, title, status, notes)
values (50, '【テストユーザーの行】', 'paused', '自分の画面に出たらRLSが効いていない')
returning user_id, day, title;
-- → アプリ（自分でログイン）をリロードして、Day 50 が未着手のままなのを見ておく

-- ===== 実験1: RLSを無効にする =====
-- (Role: postgres)
alter table public.days disable row level security;
-- → ログインなしのcurl: 401 permission denied（GRANTで止まる）
-- → アプリ: Day 50 が「中断」になり、テストユーザーの行が自分のデータとして混ざる
-- 元に戻す (Role: postgres)
alter table public.days enable row level security;

-- ===== 実験2: よくある書き間違い「ログインしていれば誰でも」 =====
-- (Role: postgres)
alter policy "days: 自分の行を読む" on public.days using ((select auth.uid()) is not null);
-- → アプリ: Day 50 が見える（「RLS enabled」のままでも）
-- 元に戻す (Role: postgres)
alter policy "days: 自分の行を読む" on public.days using ((select auth.uid()) = user_id);

-- ===== 実験3: UPDATEの with check =====
-- (Role: authenticated・自分) 自分の行の user_id を、テストユーザーに書き換えようとする
update public.days set user_id = '<テストユーザーのid>' where day = <自分が保存した日>
returning user_id, day, title;
-- → ERROR: 42501: new row violates row-level security policy for table "days"
-- (Role: authenticated・自分) 他人の行を書き換えようとする
update public.days set title = '書き換えた' where day = 50
returning user_id, day, title;
-- → Success. No rows returned（エラーではなく0行。存在しない行と区別できない）

-- ===== 後片付け (Role: postgres) =====
-- ポリシーの中身が元どおり（auth.uid() = user_id）か
select policyname, cmd, qual, with_check from pg_policies where tablename = 'days';
-- テストユーザーと Day 50 の行は、RLSの目印として残す（自分の画面に Day 50 の赤が出たらおかしい）。
-- 外からテストユーザーでログインされないよう、Emailプロバイダーを無効にした（README ステップ3）。

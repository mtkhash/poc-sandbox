-- DB が変わったら Next.js に知らせ、作り置きを捨てさせる（Supabase の Database Webhooks と同じ仕組みを自分で書く）。
-- Server Action を通らない書き込み（Studio・SQL・別のプログラム）でも、ページが古いまま残らないようにする（ステップ2で見た問題）
create extension if not exists pg_net with schema extensions;   -- DB から HTTP を送る。送るのは COMMIT の後に裏の worker が行う

-- 送り先と合言葉。private スキーマはデータ API（PostgREST）に出していないので、anon・service_role からは読めない。
-- 値はマイグレーションに書かず、環境ごとに入れる（手元は seed.sql）
create schema if not exists private;
create table private.settings (key text primary key, value text not null);

create function private.notify_revalidate()
returns trigger
language plpgsql
security definer
set search_path = ''
as $$
declare
  v_url text := (select value from private.settings where key = 'revalidate_url');
  v_secret text := (select value from private.settings where key = 'revalidate_secret');
  v_ids bigint[];
begin
  if v_url is null then return null; end if;   -- 設定のない環境では何もしない
  -- 文（INSERT・UPDATE・DELETE の1回）ごとに1度だけ呼ばれ、変わった行は「遷移テーブル」new_rows・old_rows で受け取る。
  -- 行ごとのトリガーにすると、10万件の INSERT で10万回送ってしまう
  if tg_op = 'INSERT' then
    v_ids := array(select id from new_rows);
  else
    v_ids := array(select id from old_rows);   -- UPDATE・DELETE は、変わる前の行が載っていたページを捨てる
  end if;
  perform net.http_post(
    url := v_url,
    headers := jsonb_build_object('Content-Type', 'application/json', 'X-Revalidate-Secret', v_secret),
    -- 100件を超えたら、id を並べずに「全部」とだけ送る（Next.js 側は全ページに付けた 'posts' を捨てる）
    body := jsonb_build_object('op', tg_op, 'ids', case when cardinality(v_ids) <= 100 then to_jsonb(v_ids) end)
  );
  return null;
end;
$$;

-- 遷移テーブルは、1つのトリガーに1つの操作しか書けない
create trigger posts_revalidate_insert after insert on public.posts
  referencing new table as new_rows for each statement execute function private.notify_revalidate();
create trigger posts_revalidate_update after update on public.posts
  referencing old table as old_rows for each statement execute function private.notify_revalidate();
create trigger posts_revalidate_delete after delete on public.posts
  referencing old table as old_rows for each statement execute function private.notify_revalidate();

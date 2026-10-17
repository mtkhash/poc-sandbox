-- 自動公開をオフにしても、postgres が public に作ったテーブルには TRUNCATE・REFERENCES・TRIGGER・MAINTAIN が付く（day13 と同じ）。
-- TRUNCATE には RLS が効かないので外す
revoke truncate, references, trigger, maintain on public.posts from anon, authenticated, service_role;

-- 投稿・削除は、テーブルへの INSERT・DELETE を anon に許さず、この2つの関数だけに通す。
-- security definer は「関数の持ち主（postgres）の権限で動く」。anon は関数を呼べるだけで、テーブルには触れない。
-- search_path を空にして、呼ぶ側が同じ名前の関数・テーブルを差し込めないようにする（名前は全部スキーマ付きで書く）

-- 削除キーは bcrypt（pgcrypto の crypt と gen_salt('bf')）でハッシュにする。平文のキーは DB の外にも中にも残さない
create function public.create_post(p_name text, p_body text, p_delete_key text)
returns bigint
language plpgsql
security definer
set search_path = ''
as $$
declare
  v_name text := coalesce(nullif(btrim(p_name), ''), '名無しさん');
  v_body text := btrim(replace(coalesce(p_body, ''), E'\r\n', E'\n'));   -- CRLF を LF に（day17 と同じ）
  v_key text := coalesce(p_delete_key, '');
  v_id bigint;
begin
  -- Next.js の Server Action でも確かめるが、この関数はブラウザから直接（/rest/v1/rpc/create_post）も呼べるので、DB でも確かめる。
  -- CHECK 制約に任せると、違反のエラーの details に行がまるごと載り、PostgREST がそのまま返す。
  -- security definer の中は持ち主（postgres）として動くので、anon には見えない削除キーのハッシュまで出た
  if char_length(v_name) > 30 then raise exception 'name' using errcode = 'check_violation'; end if;
  if char_length(v_body) not between 1 and 500 then raise exception 'body' using errcode = 'check_violation'; end if;
  if char_length(v_key) > 16 then raise exception 'delete_key' using errcode = 'check_violation'; end if;
  insert into public.posts (name, body, delete_key_hash)
  values (
    v_name,
    v_body,
    -- gen_salt('bf') の既定は cost 6（2^6 回）。PHP の password_hash・Laravel と同じ 10 にする
    case when v_key = '' then '' else extensions.crypt(v_key, extensions.gen_salt('bf', 10)) end
  )
  returning id into v_id;
  return v_id;
end;
$$;

-- 消せたら true。「投稿がない」と「削除キーが違う」は言い分けない（day17 と同じ）
create function public.delete_post(p_id bigint, p_delete_key text)
returns boolean
language plpgsql
security definer
set search_path = ''
as $$
begin
  delete from public.posts
  where id = p_id
    and delete_key_hash <> ''   -- 空のハッシュは消せない投稿
    and delete_key_hash = extensions.crypt(coalesce(p_delete_key, ''), delete_key_hash);
  return found;
end;
$$;

-- 関数は既定で PUBLIC（全員）が実行できる。auto_expose_new_tables = false はテーブルにしか効かないので、自分で絞る。
-- anon に許すと、Next.js を通らずに /rest/v1/rpc/create_post を直接呼べ、Next.js の作り置き（updateTag）が古いまま残った。
-- 呼べるのを Next.js が持つ secret キー（service_role）だけにする。service_role にはテーブルの権限を付けていないので、
-- secret キーでできるのは、この2つの関数を呼ぶことだけ（RLS は飛ばせても、GRANT のない表は読めない）
revoke execute on function public.create_post(text, text, text), public.delete_post(bigint, text) from public;
grant execute on function public.create_post(text, text, text), public.delete_post(bigint, text) to service_role;

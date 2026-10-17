-- 練習用の投稿 45 件（day18 の PostSeeder・day19 の 02_posts.js と同じ）。supabase db reset のたびに入れ直す
insert into public.posts (name, body, created_at)
select '名無しさん', 'テスト投稿 ' || i, now() - (45 - i) * interval '1 minute'
from generate_series(1, 45) as i;

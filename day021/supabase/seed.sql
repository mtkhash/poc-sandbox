-- 練習用の投稿 45 件（day18 の PostSeeder・day19 の 02_posts.js と同じ）。supabase db reset のたびに入れ直す
insert into public.posts (name, body, created_at)
select '名無しさん', 'テスト投稿 ' || i, now() - (45 - i) * interval '1 minute'
from generate_series(1, 45) as i;

-- 手元の Next.js（Docker の app）に、DB の変更を知らせる先（ステップ3）。合言葉は手元だけで使う練習用の値
insert into private.settings (key, value) values
  ('revalidate_url', 'http://host.docker.internal:8089/api/revalidate'),
  ('revalidate_secret', 'local-revalidate-secret');

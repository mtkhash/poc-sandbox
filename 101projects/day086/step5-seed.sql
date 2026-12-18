-- ステップ5: SNS（products/sns/db/migrations/001_init.sql・015_likes_user.sql）と同じ形の users・posts・likes を別の DB に作り、種を入れる
-- 1 万人・投稿 100 万件（90 日に散らす）・いいね約 500 万件
CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  name text NOT NULL UNIQUE,
  display_name text NOT NULL,
  bio text NOT NULL DEFAULT '',
  is_private boolean NOT NULL DEFAULT false,
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE posts (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  author_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  body text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX posts_author_id ON posts (author_id, id DESC);
CREATE TABLE likes (
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  post_id uuid NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (post_id, user_id)
);
CREATE INDEX likes_user ON likes (user_id, post_id);

SELECT setseed(0.86);
INSERT INTO users (name, display_name, password_hash, created_at)
SELECT 'u' || g, 'ユーザー' || g, 'x', '2026-09-01'::timestamptz + g * interval '1 minute' FROM generate_series(1, 10000) g;
CREATE TEMP TABLE uids AS SELECT row_number() OVER () AS n, id FROM users;
INSERT INTO posts (id, author_id, body, created_at)
SELECT uuidv7(t - now()), u.id, '投稿 ' || g || ' ' || repeat('あ', (random() * 60)::int), t
FROM (SELECT g, '2026-09-15'::timestamptz + random() * interval '90 days' AS t, 1 + (random() ^ 2 * 9999)::int AS a FROM generate_series(1, 1000000) g) s
JOIN uids u ON u.n = s.a;
CREATE TEMP TABLE pids AS SELECT row_number() OVER () AS n, id, created_at FROM posts;
-- 人気に偏りを付ける（random()^3 で若い番号の投稿にいいねが集まる）
INSERT INTO likes (user_id, post_id, created_at)
SELECT u.id, p.id, p.created_at + random() * interval '2 days'
FROM (SELECT 1 + (random() * 9999)::int AS a, 1 + (random() ^ 3 * 999999)::int AS b FROM generate_series(1, 5200000)) s
JOIN uids u ON u.n = s.a JOIN pids p ON p.n = s.b
ON CONFLICT DO NOTHING;
VACUUM ANALYZE users; VACUUM ANALYZE posts; VACUUM ANALYZE likes;
SELECT 'users', count(*) FROM users UNION ALL SELECT 'posts', count(*) FROM posts UNION ALL SELECT 'likes', count(*) FROM likes
UNION ALL SELECT 'DB の大きさ MB', pg_database_size('sns') / 1000000;

-- day57 ステップ1: 負荷試験の種。load0001〜load2000、1人10件の投稿、50フォロー、いいね（1投稿あたり平均2件）。
-- 何度流しても同じ結果になるよう、load* を消してから、乱数の種を固定して入れる
-- psql -v ON_ERROR_STOP=1 -U app -d sns < seed.sql
BEGIN;
DELETE FROM users WHERE name ~ '^load[0-9]{4}$';
SELECT setseed(0.57);

-- パスワードは全員 load-password-day57-xyz（bcrypt cost 10 のハッシュを1つ作って使い回す）
INSERT INTO users (id, name, display_name, password_hash, created_at)
SELECT uuidv7(make_interval(days => -30, secs => i)), format('load%s', lpad(i::text, 4, '0')), format('負荷 %s', i),
       '$2a$10$fxq/VS2F9at8N8QqeqfjpOUfCSArI5ixDf/JAegokjXY45riZ1Y0y', now() - interval '30 days' + make_interval(secs => i)
FROM generate_series(1, 2000) i;

-- 投稿: 30日前から今までに散らす。id（uuidv7）の時刻を created_at に合わせる（タイムラインは id の順）
INSERT INTO posts (id, author_id, body, created_at)
SELECT uuidv7(-t), u.id, format('%s の投稿 %s', u.name, k), now() - t
FROM (SELECT id, name, row_number() OVER (ORDER BY name) n FROM users WHERE name ~ '^load[0-9]{4}$') u,
     generate_series(1, 10) k,
     LATERAL (SELECT make_interval(secs => ((u.n * 10 + k) * 129.6)::int) AS t) s;

-- フォロー: 1人50人（自分以外から乱数で）
INSERT INTO follows (follower_id, followee_id, status)
SELECT f.id, x.id, 'accepted'
FROM (SELECT id FROM users WHERE name ~ '^load[0-9]{4}$') f,
     LATERAL (SELECT id FROM users WHERE name ~ '^load[0-9]{4}$' AND id <> f.id ORDER BY random() + (f.id = f.id)::int LIMIT 50) x;

-- いいね: 各投稿に 0〜4 人（平均2）
INSERT INTO likes (user_id, post_id)
SELECT DISTINCT l.id, p.id
FROM (SELECT p.id, floor(random() * 5)::int c FROM posts p JOIN users a ON a.id = p.author_id WHERE a.name ~ '^load[0-9]{4}$') p,
     LATERAL (SELECT id FROM users WHERE name ~ '^load[0-9]{4}$' ORDER BY random() + (p.id = p.id)::int LIMIT p.c) l
ON CONFLICT DO NOTHING;
COMMIT;
ANALYZE;

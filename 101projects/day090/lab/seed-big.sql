-- day90 ステップ4: 復元の量を増やす種。利用者 10 万・投稿 300 万（35 日に散らす）・いいね 300 万・フォロー 100 万。
-- 本文は暗号文と同じ大きさ（128 バイト）の乱数。読めるかは check.py が API で作る投稿で見る
\set ON_ERROR_STOP 1
SELECT setseed(0.9);
CREATE TEMP TABLE u AS SELECT i, uuidv7(make_interval(days => -36, secs => i)) id FROM generate_series(1, 100000) i;
CREATE UNIQUE INDEX ON u (i);
INSERT INTO users (id, name, display_name, password_hash, created_at)
SELECT id, 'big' || lpad(i::text, 6, '0'), '大量 ' || i, '$2a$10$fxq/VS2F9at8N8QqeqfjpOUfCSArI5ixDf/JAegokjXY45riZ1Y0y', now() - interval '36 days' FROM u;
CREATE TEMP TABLE p AS SELECT n, uuidv7(make_interval(secs => -(3000001 - n))) id, 1 + floor(random() * 100000)::int a FROM generate_series(1, 3000000) n;
CREATE INDEX ON p (a); ANALYZE u; ANALYZE p;
INSERT INTO posts (id, author_id, body_enc, created_at)
SELECT p.id, u.id, (SELECT string_agg(uuid_send(gen_random_uuid()), ''::bytea) FROM generate_series(1, 8 + p.n * 0)), now() - make_interval(secs => 3000001 - p.n)
FROM p JOIN u ON u.i = p.a;
INSERT INTO likes (user_id, post_id) SELECT u.id, p.id FROM p JOIN u ON u.i = 1 + (p.n::bigint * 7919) % 100000;
INSERT INTO follows (follower_id, followee_id, status)
SELECT a.id, b.id, 'accepted' FROM u a CROSS JOIN generate_series(1, 10) k JOIN u b ON b.i = 1 + (a.i + k * 7919) % 100000;
VACUUM ANALYZE;
SELECT pg_size_pretty(pg_database_size('sns'));

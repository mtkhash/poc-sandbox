-- day71 の計測用（day70 と同じ）のデータ: 投稿 200 件・各コメント 5 件（docker compose exec -T db psql -U app board < seed/seed.sql）
TRUNCATE posts CASCADE;
INSERT INTO posts (title, body, author_name)
SELECT 'タイトル ' || g, repeat('本文の文。', 40), 'user' || (g % 10)
FROM generate_series(1, 200) g;
INSERT INTO comments (post_id, body, author_name)
SELECT p.id, 'コメント ' || c, 'user' || (c % 7)
FROM posts p CROSS JOIN generate_series(1, 5) c
ORDER BY p.id, c;
SELECT (SELECT count(*) FROM posts) AS posts, (SELECT count(*) FROM comments) AS comments;

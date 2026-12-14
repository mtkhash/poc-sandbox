-- 利用者の問い合わせ: 1 人の投稿を新しい順に 20 件（SNS のプロフィールと同じく posts_author_id を引く）
\set a random(1, 10000)
SELECT p.id, p.body, p.created_at FROM posts p JOIN users u ON u.id = p.author_id WHERE u.name = 'u' || :a ORDER BY p.id DESC LIMIT 20;

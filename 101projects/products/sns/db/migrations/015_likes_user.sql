-- 「この人がいいねした行」を引く向きの索引（day57 ステップ3）。
-- 主キー（post_id, user_id）は投稿から引く向きだけで、タイムラインの「自分がいいねしたか」（EXISTS ... l.user_id = $1）で、
-- Postgres は likes を全部読んで（Seq Scan）この人の分をハッシュにしていた。いいねが増えるほど、タイムラインの1回ごとに読む行が増える
CREATE INDEX likes_user ON likes (user_id, post_id);

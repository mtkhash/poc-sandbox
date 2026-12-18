-- day59 ステップ4 の後片付け: expand/contract の往復で、body が列の最後（id・author_id・created_at・body）に回った。
-- 001_init.sql と同じ並び（id・author_id・body・created_at）に作り直す。負荷を止めてから流す（表を丸ごと作り直す）
BEGIN;
ALTER TABLE posts RENAME TO posts_old;
ALTER TABLE posts_old RENAME CONSTRAINT posts_pkey TO posts_old_pkey;
ALTER TABLE posts_old RENAME CONSTRAINT posts_body_check TO posts_old_body_check;
ALTER TABLE posts_old RENAME CONSTRAINT posts_author_id_fkey TO posts_old_author_id_fkey;
ALTER INDEX posts_author_id RENAME TO posts_old_author_id;
CREATE TABLE posts (
  id         uuid        PRIMARY KEY DEFAULT uuidv7(),
  author_id  uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  body       text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 280 AND body ~ '\S'),
  created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO posts (id, author_id, body, created_at) SELECT id, author_id, body, created_at FROM posts_old;
CREATE INDEX posts_author_id ON posts (author_id, id DESC);
GRANT SELECT, INSERT, UPDATE, DELETE ON posts TO sns_social;
ALTER TABLE likes DROP CONSTRAINT likes_post_id_fkey, ADD CONSTRAINT likes_post_id_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE;
ALTER TABLE moderations DROP CONSTRAINT moderations_post_id_fkey, ADD CONSTRAINT moderations_post_id_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE;
ALTER TABLE post_media DROP CONSTRAINT post_media_post_id_fkey, ADD CONSTRAINT post_media_post_id_fkey FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE;
DROP TABLE posts_old;
-- PostgreSQL 18 は NOT NULL にも名前を付ける。posts_old が元の名前を持っていたので、新しい表は …_not_null1 になる。元の名前に戻す
ALTER TABLE posts RENAME CONSTRAINT posts_id_not_null1 TO posts_id_not_null;
ALTER TABLE posts RENAME CONSTRAINT posts_author_id_not_null1 TO posts_author_id_not_null;
ALTER TABLE posts RENAME CONSTRAINT posts_body_not_null1 TO posts_body_not_null;
ALTER TABLE posts RENAME CONSTRAINT posts_created_at_not_null1 TO posts_created_at_not_null;
COMMIT;
ANALYZE posts;

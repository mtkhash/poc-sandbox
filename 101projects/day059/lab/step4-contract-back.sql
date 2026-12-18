-- day59 ステップ4 (b) 逆向きの contract（text を消し、body を本物に。CHECK の名前は 001 と同じ posts_body_check）
SET lock_timeout = '1s';
BEGIN;
DROP TRIGGER posts_sync_body ON posts;
DROP FUNCTION posts_sync_body();
ALTER TABLE posts ALTER COLUMN body SET NOT NULL;
ALTER TABLE posts ADD CONSTRAINT posts_body_check CHECK (char_length(body) BETWEEN 1 AND 280 AND body ~ '\S');
ALTER TABLE posts DROP COLUMN text;
COMMIT;

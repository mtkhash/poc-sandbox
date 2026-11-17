-- day59 ステップ4 (b) contract: 旧版（body）が1台もいなくなってから。text を本物にし、body を消す
SET lock_timeout = '1s';
BEGIN;
DROP TRIGGER posts_sync_text ON posts;
DROP FUNCTION posts_sync_text();
-- NOT NULL と CHECK は、全部の行を確かめる間 ACCESS EXCLUSIVE を持つ（2.9 万行なので短い。大きい表なら CHECK (...) NOT VALID → VALIDATE に分ける）
ALTER TABLE posts ALTER COLUMN text SET NOT NULL;
ALTER TABLE posts ADD CONSTRAINT posts_text_check CHECK (char_length(text) BETWEEN 1 AND 280 AND text ~ '\S');
ALTER TABLE posts DROP COLUMN body;
COMMIT;

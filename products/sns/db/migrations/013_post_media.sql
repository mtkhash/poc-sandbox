-- 投稿に添えた画像（day55 ステップ5）。upload_id を一意にして、1枚の画像は1つの投稿にだけ付く。
-- 投稿を消すと行は CASCADE で消えるが、ストレージの物は消えない。どの投稿にも付いていない画像は、api が一定の間隔で消す
CREATE TABLE post_media (
  post_id   uuid     NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  position  smallint NOT NULL,
  upload_id uuid     NOT NULL UNIQUE REFERENCES uploads (id),
  PRIMARY KEY (post_id, position)
);

-- attached = 投稿に付けた（付けた後は投稿を消しても ready に戻さない。もう一度は付けられない）。
-- deleting = 消すと決めた（ストレージを消してから行を消す。途中で失敗したら、次に回った時にやり直す）
ALTER TABLE uploads DROP CONSTRAINT uploads_state_check;
ALTER TABLE uploads ADD CONSTRAINT uploads_state_check CHECK (state IN ('pending', 'ready', 'rejected', 'attached', 'deleting'));

GRANT SELECT, INSERT, DELETE ON post_media TO sns_social;

-- 投稿の Idempotency-Key（day81 ステップ4）。同じ人が同じ鍵で2回送ったら、2回目は新しく作らずに1回目の投稿を返す。
-- fingerprint は本文と画像の id のハッシュ。同じ鍵で中身が違えば 422。投稿を消すと行も消える（同じ鍵で送り直すと新しく作る）
CREATE TABLE post_requests (
  author_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  key         text        NOT NULL CHECK (length(key) BETWEEN 1 AND 64),
  fingerprint bytea       NOT NULL,
  post_id     uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (author_id, key)
);
CREATE INDEX post_requests_post ON post_requests (post_id);

GRANT SELECT, INSERT, DELETE ON post_requests TO sns_social;

-- 外の利用者（自分のスクリプト・他社のシステム）が、本人の代わりに Go の API を呼ぶための API キー（day27 ステップ1）。
-- キーそのものは発行の時に1回だけ見せ、ここには SHA-256 だけを置く（リフレッシュトークンと同じ）。
-- prefix は一覧で見分けるための先頭の数文字（ハッシュからは戻せないので、別に持つ）
CREATE TABLE api_keys (
  id           uuid        PRIMARY KEY DEFAULT uuidv7(),
  user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50 AND name ~ '\S'),
  prefix       text        NOT NULL,
  key_hash     bytea       NOT NULL UNIQUE,
  scopes       text[]      NOT NULL CHECK (cardinality(scopes) > 0 AND scopes <@ ARRAY['read', 'write']),
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at   timestamptz
);
CREATE INDEX api_keys_user ON api_keys (user_id, id);

-- パスワードのリセット（day31 ステップ4）。
-- メールは登録の時に任意で受け取る。同じメールは1人まで（大文字・小文字は区別しない）。確かめはまだしていない（他人のメールでも登録できる）
ALTER TABLE users ADD COLUMN email text CHECK (email IS NULL OR (char_length(email) <= 254 AND email ~ '^[^@\s]+@[^@\s]+$'));
CREATE UNIQUE INDEX users_email ON users (lower(email));

-- リセットのトークン。リフレッシュトークンと同じく、ランダムな値をメールで送り、ここには SHA-256 だけを置く。
-- 使えるのは期限内に1回だけ。使った時に、その人のほかのトークンも used_at を入れて使えなくする
CREATE TABLE password_resets (
  token_hash bytea       PRIMARY KEY,
  user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz
);
CREATE INDEX password_resets_user ON password_resets (user_id) WHERE used_at IS NULL;

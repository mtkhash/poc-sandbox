-- メールの確認（day32 ステップ2）。users.email には、確認が済んだメールだけを置く（リセットはそこにだけ送る）。
-- day31 で確かめずに入れたメールは外す（他人のメール・打ち間違いのまま残ると、リセットで取られる）
UPDATE users SET email = NULL WHERE email IS NOT NULL;

-- 確認待ち。リセットのトークンと同じく、メールで送った値の SHA-256 だけを置く。
-- 確かめを通すのは、トークンの持ち主（user_id）としてログインしている時だけ。受信箱を持っているだけでは通らない（打ち間違えた先の人）
CREATE TABLE email_verifications (
  token_hash bytea       PRIMARY KEY,
  user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  email      text        NOT NULL CHECK (char_length(email) <= 254 AND email ~ '^[^@\s]+@[^@\s]+$'),
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz
);
CREATE INDEX email_verifications_user ON email_verifications (user_id) WHERE used_at IS NULL;

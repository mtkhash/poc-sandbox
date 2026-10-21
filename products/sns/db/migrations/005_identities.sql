-- 外の IdP（Google）のアカウントと、この SNS の利用者のひも付け（day29）。
-- 1人を指すのは (provider, subject)。Google の sub は変わらない番号で、メールは変えられる・使い回されうるので、ひも付けの鍵にしない
CREATE TABLE identities (
  provider       text        NOT NULL CHECK (provider IN ('google')),
  subject        text        NOT NULL,
  user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  email          text,                 -- 見せる・連絡用の控え。ログインの判断には使わない
  email_verified boolean     NOT NULL DEFAULT false,
  created_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (provider, subject),
  UNIQUE (user_id, provider)           -- 1人に Google のアカウントは1つまで
);

-- Google だけで登録した人は、パスワードを持たない（名前とパスワードではログインできない）
ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;

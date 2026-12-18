-- パスキー（WebAuthn。day38 ステップ5）。サーバーが持つのは公開鍵だけで、秘密鍵は利用者の端末から出ない。
-- credential は go-webauthn の Credential（公開鍵・署名の回数・フラグ）をそのまま JSON で持つ。id はその資格情報の ID（端末が決める）
CREATE TABLE passkeys (
  id           bytea       PRIMARY KEY,
  user_id      uuid        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
  credential   jsonb       NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz
);
CREATE INDEX passkeys_user_id_idx ON passkeys (user_id);

-- 登録・ログインの途中の状態（チャレンジ）。1 回使ったら消す。登録は user_id 付き、ログインは誰か分からない（NULL）
CREATE TABLE webauthn_challenges (
  id         uuid        PRIMARY KEY DEFAULT uuidv7(),
  kind       text        NOT NULL CHECK (kind IN ('register', 'login')),
  user_id    uuid        REFERENCES users(id) ON DELETE CASCADE,
  session    jsonb       NOT NULL,
  expires_at timestamptz NOT NULL
);

GRANT SELECT, INSERT, UPDATE, DELETE ON passkeys, webauthn_challenges TO sns_account;

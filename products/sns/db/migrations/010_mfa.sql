-- 2 段階認証（day38 ステップ2）。TOTP の秘密は暗号化して持つ（AES-GCM。鍵は環境変数で、DB には置かない）。
-- confirmed_at が NULL の間は、画面に出しただけで有効ではない。last_step は最後に通したコードの窓で、これ以下のコードは断る（使い回しの対策）
CREATE TABLE totp_credentials (
  user_id      uuid        PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  secret_enc   bytea       NOT NULL,
  confirmed_at timestamptz,
  last_step    bigint      NOT NULL DEFAULT 0,
  created_at   timestamptz NOT NULL DEFAULT now()
);

-- 回復コードはハッシュで持つ（1 回きり。使ったら used_at を入れる）
CREATE TABLE recovery_codes (
  user_id   uuid  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash bytea NOT NULL,
  used_at   timestamptz,
  PRIMARY KEY (user_id, code_hash)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON totp_credentials, recovery_codes TO sns_account;

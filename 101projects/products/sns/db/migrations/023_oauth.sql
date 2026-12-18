-- OAuth の認可サーバー（day68 ステップ2）。SNS が Google の役になり、MCP のクライアント（Claude など）に、利用者の同意でトークンを出す。
-- code・refresh token はどれも SHA-256 だけを置く（API キー・BFF のリフレッシュトークンと同じ）。

-- 動的なクライアント登録（RFC 7591。2026-07-28 の MCP では非推奨だが、互換のため受ける）。CIMD のクライアントは表に置かない
-- （client_id が URL で、文書をその都度取りに行く）
CREATE TABLE oauth_clients (
  client_id        text        PRIMARY KEY,
  client_name      text        NOT NULL CHECK (char_length(client_name) BETWEEN 1 AND 100),
  redirect_uris    text[]      NOT NULL CHECK (cardinality(redirect_uris) BETWEEN 1 AND 10),
  application_type text        NOT NULL CHECK (application_type IN ('native', 'web')),
  created_at       timestamptz NOT NULL DEFAULT now()
);

-- 認可コード。10 分・1 回だけ。2 回目が来たら、その code から出した refresh の系列（family_id）を止める
CREATE TABLE oauth_codes (
  code_hash      bytea       PRIMARY KEY,
  family_id      uuid        NOT NULL,
  client_id      text        NOT NULL,
  redirect_uri   text        NOT NULL,
  code_challenge text        NOT NULL,
  resource       text        NOT NULL,
  scopes         text[]      NOT NULL CHECK (cardinality(scopes) > 0 AND scopes <@ ARRAY['read', 'write']),
  user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  expires_at     timestamptz NOT NULL,
  used_at        timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now()
);

-- refresh token。使うたびに替える（同じ family_id の新しい行を足し、古い行に used_at）。使い済みが来たら系列ごと止める
CREATE TABLE oauth_refresh_tokens (
  token_hash bytea       PRIMARY KEY,
  family_id  uuid        NOT NULL,
  client_id  text        NOT NULL,
  resource   text        NOT NULL,
  scopes     text[]      NOT NULL CHECK (cardinality(scopes) > 0 AND scopes <@ ARRAY['read', 'write']),
  user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_refresh_tokens_family ON oauth_refresh_tokens (family_id);

GRANT SELECT, INSERT ON oauth_clients TO sns_account;
GRANT SELECT, INSERT, UPDATE, DELETE ON oauth_codes, oauth_refresh_tokens TO sns_account;

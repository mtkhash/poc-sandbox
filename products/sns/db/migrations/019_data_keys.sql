-- 利用者ごとの鍵で、本文・表示名・自己紹介を暗号化する（day60 ステップ3。暗号シュレッディング）。退会の時は鍵だけを消し、
-- 過去の dump に残る暗号文を読めなくする。expand の形で暗号の列を足し、暗号化の前の行（平文の列）と混ざってよい。
-- 1〜280 文字などの CHECK は平文の列にしか書けないので、暗号の列の値はアプリ（openapi.yaml の検証）だけが守る
ALTER TABLE posts ADD COLUMN body_enc bytea;
ALTER TABLE posts ALTER COLUMN body DROP NOT NULL;
ALTER TABLE posts ADD CONSTRAINT posts_body_one CHECK ((body IS NULL) <> (body_enc IS NULL));

ALTER TABLE users ADD COLUMN display_name_enc bytea, ADD COLUMN bio_enc bytea;
ALTER TABLE users ALTER COLUMN display_name DROP NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_display_name_one CHECK ((display_name IS NULL) <> (display_name_enc IS NULL));

-- account は登録の時に、id（鍵にひも付けるので Go で作る）と暗号の表示名を書き、登録の応答のために読む
GRANT INSERT (id, display_name_enc)            ON users TO sns_account;
GRANT SELECT (display_name_enc, bio_enc)       ON users TO sns_account;
GRANT SELECT (display_name_enc, bio_enc), UPDATE (display_name, display_name_enc, bio_enc) ON users TO sns_social;

-- 鍵は sns の外の DB に置く（sns の dump に鍵が入ると、古い dump から鍵ごと戻せる）。鍵の DB のバックアップは、データより短く持つ前提
CREATE ROLE sns_keys LOGIN PASSWORD 'sns_keys';
CREATE DATABASE keys OWNER sns_keys;
-- 流している人（app）のまま繋ぎ直し、表の持ち主を後で渡す。sns_keys で繋ぎ直すと、CI のように TCP とパスワードで流す時に通らない
\connect keys
CREATE TABLE user_keys (
  user_id    uuid        PRIMARY KEY,
  dek_enc    bytea       NOT NULL,  -- DEK（32バイト）を KEK（DB の外の DATA_KEK）で包んだ物。nonce ‖ 暗号文
  created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE user_keys OWNER TO sns_keys;

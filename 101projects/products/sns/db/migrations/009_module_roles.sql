-- モジュールごとの DB のロール（day36 ステップ3）。それまで Go の API は DB の superuser（app）で動いていて、
-- 「social の SQL が password_hash を読む」「account の SQL が投稿を消す」が、コードの上で止めても DB は止めなかった。
-- 表の持ち主を、ロールの権限で決める。users は分けず、列ごとの権限（GRANT … (列)）で分ける。
--   sns_account: 誰か。users の認証の列と、自分の表（refresh_tokens・identities・api_keys・password_resets・email_verifications）
--   sns_social : 何を見せるか。users のプロフィールの列と、自分の表（follows・posts・likes・moderations）
-- 2つのモジュールをまたぐ所は、権限の表に出る: account は登録の時にだけ display_name を書き（INSERT）、登録の応答 Me のために
-- プロフィールの列を読む（SELECT）。social は users の認証の列を読めず、書けない
CREATE ROLE sns_account LOGIN PASSWORD 'sns_account';
CREATE ROLE sns_social  LOGIN PASSWORD 'sns_social';

DO $$ BEGIN
  EXECUTE format('GRANT CONNECT ON DATABASE %I TO sns_account, sns_social', current_database());
END $$;
GRANT USAGE ON SCHEMA public TO sns_account, sns_social;

-- users（列ごと）。DELETE は誰にも渡さない（利用者を消す機能はまだない）
GRANT SELECT (id, name, created_at, password_hash, email, token_generation, display_name, bio, is_private) ON users TO sns_account;
GRANT INSERT (name, display_name, password_hash)               ON users TO sns_account;
GRANT UPDATE (password_hash, email, token_generation)          ON users TO sns_account;
GRANT SELECT (id, name, created_at, display_name, bio, is_private) ON users TO sns_social;
GRANT UPDATE (display_name, bio, is_private)                   ON users TO sns_social;

-- 自分の表
GRANT SELECT, INSERT, UPDATE, DELETE ON refresh_tokens, identities, api_keys, password_resets, email_verifications TO sns_account;
GRANT SELECT, INSERT, UPDATE, DELETE ON follows, posts, likes, moderations TO sns_social;

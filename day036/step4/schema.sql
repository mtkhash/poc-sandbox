-- ステップ4の実験用。表を分けた場合（account.users と social.profiles）の登録を、3つの渡し方で比べる。捨て用の DB（sns_step4）にだけ作る
DROP SCHEMA IF EXISTS account CASCADE;
DROP SCHEMA IF EXISTS social CASCADE;
CREATE SCHEMA account;
CREATE SCHEMA social;

CREATE TABLE account.users (
  id            uuid        PRIMARY KEY DEFAULT uuidv7(),
  name          text        NOT NULL UNIQUE,
  password_hash text        NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now()
);
-- social の側のプロフィール。name は account.users.name の写し（JOIN を social の中で閉じるため）
CREATE TABLE social.profiles (
  user_id      uuid    PRIMARY KEY,
  name         text    NOT NULL UNIQUE,
  display_name text    NOT NULL,
  bio          text    NOT NULL DEFAULT '',
  is_private   boolean NOT NULL DEFAULT false
);
-- account が自分の表に置く「社会に渡す知らせ」の箱（outbox）
CREATE TABLE account.outbox (
  id           bigserial   PRIMARY KEY,
  user_id      uuid        NOT NULL,
  name         text        NOT NULL,
  display_name text        NOT NULL,
  done_at      timestamptz
);

-- social の口（DB の中の関数）。持ち主 social の権限で動く（SECURITY DEFINER）。同じ user_id を2回渡しても1行（冪等）
CREATE FUNCTION social.create_profile(p_id uuid, p_name text, p_display text) RETURNS void
  LANGUAGE sql SECURITY DEFINER SET search_path = social, pg_temp
  AS $$ INSERT INTO social.profiles (user_id, name, display_name) VALUES (p_id, p_name, p_display) ON CONFLICT (user_id) DO NOTHING $$;
REVOKE EXECUTE ON FUNCTION social.create_profile FROM PUBLIC;

DROP ROLE IF EXISTS exp_account;
DROP ROLE IF EXISTS exp_social;
CREATE ROLE exp_account LOGIN PASSWORD 'exp';
CREATE ROLE exp_social  LOGIN PASSWORD 'exp';
GRANT USAGE ON SCHEMA account TO exp_account;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA account TO exp_account;
GRANT USAGE ON SEQUENCE account.outbox_id_seq TO exp_account;
GRANT USAGE ON SCHEMA social TO exp_social;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA social TO exp_social;

-- B2 の「口」: account は social の表は触れないが、この関数だけ呼べる
GRANT USAGE ON SCHEMA social TO exp_account;
GRANT EXECUTE ON FUNCTION social.create_profile TO exp_account;

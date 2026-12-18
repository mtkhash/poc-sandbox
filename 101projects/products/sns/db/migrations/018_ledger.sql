-- 消し終えた人の台帳（day60 ステップ3）。sns を古い dump から戻すと、消したはずの人が生き返る。台帳を sns の外（別の DB・別のロール）に置き、
-- 戻した後に「台帳にいて users にもいる人」を消し直す。名前は書かない（台帳そのものが、消した人の名前の控えにならないように）
ALTER TABLE erasures ALTER COLUMN name DROP NOT NULL;  -- 消し終えたら NULL にする（名前を持つのは pending の間だけ）
UPDATE erasures SET name = NULL WHERE state = 'done'; -- ステップ2の間に消し終えた分

CREATE ROLE sns_ledger LOGIN PASSWORD 'sns_ledger';
CREATE DATABASE ledger OWNER sns_ledger;
-- 流している人（app）のまま繋ぎ直し、表の持ち主を後で渡す。sns_ledger で繋ぎ直すと、CI のように TCP とパスワードで流す時に通らない
\connect ledger
CREATE TABLE erased_users (
  user_id   uuid        PRIMARY KEY,
  erased_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE erased_users OWNER TO sns_ledger;

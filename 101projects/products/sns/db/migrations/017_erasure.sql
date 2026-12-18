-- 退会（day60 ステップ2）。退会は2段に分ける: すぐ閉じる（deleted_at・世代・トークンとキーの取り消し）と、後で消す（erasures の行を消す係が拾う）。
-- 行を先に DELETE する形にしないのは、1行の DELETE が外部キーの引き金の順で止まりうる（ステップ1）こと、DB の外（画像・BFF の作り置き・他人宛ての知らせ）は
-- CASCADE が届かず、誰かが消しに行く必要があること、その途中で失敗してもやり直せる記録が要ることのため
ALTER TABLE users ADD COLUMN deleted_at timestamptz;

-- outbox。退会の受け付けと同じトランザクションで書く（閉じたのに消す依頼が抜ける、を起こさない）。
-- users への外部キーは付けない（users の行を消した後も、済んだ記録として残す）
CREATE TABLE erasures (
  user_id    uuid        PRIMARY KEY,
  name       text        NOT NULL,
  state      text        NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'done')),
  attempts   int         NOT NULL DEFAULT 0,
  last_error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  done_at    timestamptz
);
CREATE INDEX erasures_pending ON erasures (created_at) WHERE state = 'pending';

-- 消す係は account が回す（erasures の持ち主）。social の持ち物は social のロールで消し、最後に account が users の行を消す
GRANT SELECT (deleted_at), UPDATE (deleted_at) ON users TO sns_account;
GRANT DELETE ON users TO sns_account;
GRANT SELECT, INSERT, UPDATE ON erasures TO sns_account;
-- social は、退会した人が他人に残した知らせ（data の by）を消す
GRANT DELETE ON notifications TO sns_social;

-- 投稿に添える画像の切符（day55 ステップ2）。署名を出した時に pending で入れ、Go が中身を確かめたら ready（公開のバケツへ移した）、
-- 画像でなければ rejected。content_type・width・height は、書き直した表示用の物の値（ready の時だけ。ステップ3）
CREATE TABLE uploads (
  id           uuid        PRIMARY KEY,
  owner_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  size         bigint      NOT NULL,
  state        text        NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'ready', 'rejected')),
  content_type text,
  width        int,
  height       int,
  created_at   timestamptz NOT NULL DEFAULT now(),
  expires_at   timestamptz NOT NULL
);

GRANT SELECT, INSERT, UPDATE, DELETE ON uploads TO sns_social;

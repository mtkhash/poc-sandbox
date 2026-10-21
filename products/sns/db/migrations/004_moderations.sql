-- 投稿の荒らしの判定（day28）。block と判定した投稿は載せないので、ここには来ない。
-- AI を呼べずに判定せずに通した投稿は unchecked で残し、後で判定し直せるようにする（ステップ4）
CREATE TABLE moderations (
  post_id    uuid        PRIMARY KEY REFERENCES posts (id) ON DELETE CASCADE,
  verdict    text        NOT NULL CHECK (verdict IN ('ok', 'review', 'unchecked')),
  categories text[]      NOT NULL DEFAULT '{}',
  reason     text        NOT NULL DEFAULT '',
  model      text        NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
-- 人が確かめる・判定し直すものを引く向き
CREATE INDEX moderations_verdict ON moderations (verdict, created_at) WHERE verdict <> 'ok';

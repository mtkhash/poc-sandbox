-- 人の確認（day67 ステップ5）。確かめる人は表に置き、要求ごとに引く（JWT に入れると、外してもトークンの期限まで効く。day32）。
-- 任命する画面は作らない（権限を配る画面は、それ自体が守る対象になる）。手で入れる:
--   INSERT INTO moderators (user_id) SELECT id FROM users WHERE name = 'carol';
CREATE TABLE moderators (
  user_id    uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now()
);
-- 決めた記録。足すだけで、書き換えない。確かめる人は鍵アカウントの投稿も読む（canSeeSQL を通らない、ただ1つの道）ので、誰が何を決めたかを残す。
-- 確かめる人が退会しても記録は残す（moderator_id は NULL になる）。投稿が消えたら記録も消える（退会の消す係の範囲）
CREATE TABLE moderation_decisions (
  id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  post_id      uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  moderator_id uuid        REFERENCES users (id) ON DELETE SET NULL,
  action       text        NOT NULL CHECK (action IN ('keep', 'hide')),
  note         text        NOT NULL DEFAULT '' CHECK (length(note) <= 500),
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX moderation_decisions_post ON moderation_decisions (post_id, id);
GRANT SELECT ON moderators TO sns_social;
GRANT SELECT, INSERT ON moderation_decisions TO sns_social;

-- 利用者宛ての知らせ（day56 ステップ2）。配る前に書いておき、切れていた間の分を、SSE の Last-Event-ID より後の行で出し直す。
-- id は SSE の id: に使う。identity は単調に増える（並んで書くと、コミットの順と id の順は前後しうる）
CREATE TABLE notifications (
  id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  type       text        NOT NULL,
  data       jsonb       NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_id ON notifications (user_id, id);

GRANT SELECT, INSERT ON notifications TO sns_social;
GRANT USAGE ON SEQUENCE notifications_id_seq TO sns_social;

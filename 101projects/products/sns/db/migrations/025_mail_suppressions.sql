-- メールを送らない宛先（day95 ステップ3）。SES の bounce（Permanent）と苦情の知らせを SQS から受けて入れる。
-- SES のアカウントの suppression list とは別に持つ。送る前に Go が止めるので、画面で「届かない」と言え、業者を替えても残る
CREATE TABLE mail_suppressions (
  email      text        PRIMARY KEY CHECK (email = lower(email)),
  reason     text        NOT NULL CHECK (reason IN ('bounce', 'complaint')),
  detail     text        NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT, UPDATE, DELETE ON mail_suppressions TO sns_account;

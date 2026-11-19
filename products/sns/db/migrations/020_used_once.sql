-- 1回だけ通す値（day60 ステップ5）。Google のログインの nonce と、Back-Channel Logout の logout token の jti。
-- それまで nonce は「ID トークンの中の値と、BFF が渡す値が同じか」を照らすだけで、同じ ID トークン＋nonce の組が、ID トークンの期限（1時間）まで何度でも通った。
-- 値そのものは置かず SHA-256 だけを置く（表が漏れても、使いかけの nonce を差し込めない）。expires_at を過ぎた行は、消す係のついでに消す
-- （それより後は、ID トークン・logout token の期限の確かめで断られるので、覚えておく必要がない）
CREATE TABLE used_once (
  kind       text        NOT NULL CHECK (kind IN ('nonce', 'logout_jti')),
  value_hash bytea       NOT NULL,
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (kind, value_hash)
);
CREATE INDEX used_once_expires ON used_once (expires_at);
GRANT SELECT, INSERT, DELETE ON used_once TO sns_account;

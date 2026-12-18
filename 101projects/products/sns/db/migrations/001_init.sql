-- SNS（day25 で作った）。IDは PostgreSQL 18 の uuidv7()（時刻順に並ぶので、投稿の id の順がそのまま新しい順になる）。
-- 文字数・空白だけの禁止は、openapi.yaml と同じ決まりを DB にも書く（API の検証を通らずに入る経路があっても守る。day23 と同じ）

CREATE TABLE users (
  id            uuid        PRIMARY KEY DEFAULT uuidv7(),
  name          text        NOT NULL UNIQUE CHECK (name ~ '^[A-Za-z0-9_-]{1,30}$'),
  display_name  text        NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 50 AND display_name ~ '\S'),
  bio           text        NOT NULL DEFAULT '' CHECK (char_length(bio) <= 160),
  is_private    boolean     NOT NULL DEFAULT false,  -- 鍵アカウント
  password_hash text        NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now()
);

-- リフレッシュトークン（day23 と同じ）。SHA-256 だけを置き、使い回されたら鎖（family）ごと止める
CREATE TABLE refresh_tokens (
  token_hash bytea       PRIMARY KEY,
  user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  family     uuid        NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  revoked_at timestamptz
);
CREATE INDEX refresh_tokens_family ON refresh_tokens (family);

-- フォロー。鍵アカウントへのフォローは pending で入り、承認されると accepted になる
CREATE TABLE follows (
  follower_id uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  followee_id uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  status      text        NOT NULL CHECK (status IN ('pending', 'accepted')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (follower_id, followee_id),
  CHECK (follower_id <> followee_id)
);
-- 「この人のフォロワー」「承認待ち」を引く向き（主キーは「この人がフォローしている人」の向き）
CREATE INDEX follows_followee ON follows (followee_id, status);

CREATE TABLE posts (
  id         uuid        PRIMARY KEY DEFAULT uuidv7(),
  author_id  uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  body       text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 280 AND body ~ '\S'),
  created_at timestamptz NOT NULL DEFAULT now()
);
-- その人の投稿を新しい順に（タイムラインは author_id IN (...) で、この索引を人数ぶん辿る）
CREATE INDEX posts_author_id ON posts (author_id, id DESC);

-- いいね。主キーで1人1回
CREATE TABLE likes (
  user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  post_id    uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (post_id, user_id)
);

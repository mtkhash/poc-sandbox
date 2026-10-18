-- day14 の掲示板に、利用者・セッション・リフレッシュトークンを足す。IDは PostgreSQL 18 の uuidv7()。
-- 文字数・空白だけの禁止は、openapi.yaml と同じ決まりをDBにも書く（APIの検証を通らずに入る経路があっても守る）。

-- 利用者。パスワードは bcrypt のハッシュだけを持つ。role は認可（管理者は他人の投稿も消せる）に使う。
-- github_id は GitHub でログインした人（ステップ6）。パスワードでも GitHub でもログインできるよう、どちらも任意
CREATE TABLE users (
  id            uuid        PRIMARY KEY DEFAULT uuidv7(),
  name          text        NOT NULL UNIQUE CHECK (name ~ '^[A-Za-z0-9_-]{1,30}$'),
  password_hash text,
  github_id     bigint      UNIQUE,
  role          text        NOT NULL DEFAULT 'member' CHECK (role IN ('member', 'admin')),
  created_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (password_hash IS NOT NULL OR github_id IS NOT NULL)
);

-- セッション。Cookie に入れるのはランダムな値で、DB にはその SHA-256 だけを置く
-- （DB が漏れても、そのまま Cookie として使える値は出ない。パスワードと同じ考え方。速いハッシュで足りるのは、元が十分に長いランダムな値だから）
CREATE TABLE sessions (
  token_hash bytea       PRIMARY KEY,
  user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL
);

-- リフレッシュトークン。セッションと同じく SHA-256 だけを置く。
-- family は「最初のログインから続く1本の鎖」。使い終わったトークン（used_at あり）がもう一度来たら、盗まれたとみなして鎖ごと止める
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

-- 投稿の書いた人は users を指す（day14 の author_name は、誰でも好きな名前を名乗れた）
CREATE TABLE posts (
  id         uuid        PRIMARY KEY DEFAULT uuidv7(),
  title      text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100 AND title ~ '\S'),
  body       text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000 AND body ~ '\S'),
  author_id  uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- 投稿を消すとコメントも消える（ON DELETE CASCADE）
CREATE TABLE comments (
  id         uuid        PRIMARY KEY DEFAULT uuidv7(),
  post_id    uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  body       text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 500 AND body ~ '\S'),
  author_id  uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- 投稿ごとのコメントの一覧（post_id で絞り、id の順に並べる）を、索引だけで辿れるようにする
CREATE INDEX comments_post_id_id ON comments (post_id, id);

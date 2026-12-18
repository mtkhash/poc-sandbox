-- 掲示板の投稿とコメント。IDは PostgreSQL 18 の uuidv7()（時刻順に並ぶので、そのままページングのカーソルにする）。
-- 文字数・空白だけの禁止は、openapi.yaml と同じ決まりをDBにも書く（APIの検証を通らずに入る経路があっても守る）。
-- そのぶん、決まりを変える時は2か所を直すことになる（ステップ7）。
CREATE TABLE posts (
  id          uuid        PRIMARY KEY DEFAULT uuidv7(),
  title       text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100 AND title ~ '\S'),
  body        text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000 AND body ~ '\S'),
  author_name text        NOT NULL CHECK (char_length(author_name) BETWEEN 1 AND 30 AND author_name ~ '\S'),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- 投稿を消すとコメントも消える（ON DELETE CASCADE）
CREATE TABLE comments (
  id          uuid        PRIMARY KEY DEFAULT uuidv7(),
  post_id     uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  body        text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 500 AND body ~ '\S'),
  author_name text        NOT NULL CHECK (char_length(author_name) BETWEEN 1 AND 30 AND author_name ~ '\S'),
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- 投稿ごとのコメントの一覧（post_id で絞り、id の順に並べる）を、索引だけで辿れるようにする
CREATE INDEX comments_post_id_id ON comments (post_id, id);

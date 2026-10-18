-- BFF（Next.js）が持つログインの状態。Go の表（sns）とは別の DB・別のユーザーにし、BFF から Go の表を直接読めないようにする
-- （BFF が DB を直接読むと、Go に置いた見える範囲の決まりを通らない道ができる）
CREATE ROLE bff LOGIN PASSWORD 'bff';
CREATE DATABASE bff OWNER bff;
REVOKE CONNECT ON DATABASE sns FROM PUBLIC;

\connect bff bff

-- ブラウザの Cookie（sid）には32バイトのランダムな値を入れ、ここにはその SHA-256 だけを置く（day23 のセッションと同じ）。
-- Go から受け取ったトークンの組は、ブラウザに渡さずここに置く。BFF は Go へそのまま送るのでハッシュにできず、
-- AES-256-GCM で暗号化して置く（鍵は DB の外の BFF_TOKEN_KEY。表だけが漏れても使えない）
CREATE TABLE bff_sessions (
  sid_hash          bytea       PRIMARY KEY,
  user_name         text        NOT NULL,
  access_token_enc  bytea       NOT NULL,
  access_expires_at timestamptz NOT NULL,
  refresh_token_enc bytea       NOT NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  expires_at        timestamptz NOT NULL
);

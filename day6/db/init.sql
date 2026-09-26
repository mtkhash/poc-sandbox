-- PostgreSQL公式イメージは、データが空の初回起動時だけ /docker-entrypoint-initdb.d/ のSQLを実行する
-- （ボリュームにデータが残っている2回目以降は実行されない）
CREATE TABLE links (
    -- 一覧の並び順用の連番。作成日時は同時刻になりうるので並び順には使わない
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code       TEXT        NOT NULL UNIQUE,
    url        TEXT        NOT NULL,
    clicks     BIGINT      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

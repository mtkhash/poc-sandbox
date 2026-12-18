-- PostgreSQL公式イメージは、データが空の初回起動時だけ /docker-entrypoint-initdb.d/ のSQLを名前順に実行する
-- （ボリュームにデータが残っている2回目以降は実行されない。既存のボリュームには手で流す。day006/README.md 参照）。
-- どのファイルも、何度流しても同じ結果になるように書く（どこまで流したかを記録する仕組みがないため）
CREATE TABLE IF NOT EXISTS links (
    -- 一覧の並び順用の連番。作成日時は同時刻になりうるので並び順には使わない
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code       TEXT        NOT NULL UNIQUE,
    url        TEXT        NOT NULL,
    clicks     BIGINT      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

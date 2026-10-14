-- ステップ6: インデックス。手元の動いているDBには、root で ALTER TABLE して足した（このファイルは、データが空の時に作り直す用）
-- bbs_app にはテーブルを作り変える権限（INDEX・ALTER）がないので、アプリからは足せない
ALTER TABLE bbs.posts
    ADD INDEX idx_created_at (created_at),  -- 日時の新しい順に並べる時
    ADD INDEX idx_name (name);              -- 名前で探す時

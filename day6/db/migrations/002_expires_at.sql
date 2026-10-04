-- day11: 有効期限。NULLなら無期限。期限切れの行は api cleanup（定期実行するバッチ）が消す
ALTER TABLE links ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

-- バッチの WHERE expires_at < now() 用。無期限（NULL）の行は対象にならないので索引にも入れない（部分インデックス）
CREATE INDEX IF NOT EXISTS links_expires_at_idx ON links (expires_at) WHERE expires_at IS NOT NULL;

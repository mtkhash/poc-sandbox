-- レプリケーション用のロール（day58 ステップ1）。replica は初回にこのロールで pg_basebackup し、その後も WAL を受け取る。
-- 表の権限は要らない（REPLICATION は WAL を丸ごと読む権限で、行ごとの GRANT とは別）。接続の許可は db/pg_hba.conf
CREATE ROLE sns_repl REPLICATION LOGIN PASSWORD 'sns_repl';

-- day90 ステップ5: 期限のある表の、期限切れのまま残る行
SELECT 'refresh_tokens' t, count(*) n, count(*) FILTER (WHERE expires_at < now()) expired, min(expires_at)::date oldest, pg_size_pretty(pg_total_relation_size('refresh_tokens')) FROM refresh_tokens
UNION ALL SELECT 'oauth_refresh_tokens', count(*), count(*) FILTER (WHERE expires_at < now()), min(expires_at)::date, pg_size_pretty(pg_total_relation_size('oauth_refresh_tokens')) FROM oauth_refresh_tokens
UNION ALL SELECT 'oauth_codes', count(*), count(*) FILTER (WHERE expires_at < now()), min(expires_at)::date, pg_size_pretty(pg_total_relation_size('oauth_codes')) FROM oauth_codes
UNION ALL SELECT 'password_resets', count(*), count(*) FILTER (WHERE expires_at < now()), min(expires_at)::date, '' FROM password_resets
UNION ALL SELECT 'email_verifications', count(*), count(*) FILTER (WHERE expires_at < now()), min(expires_at)::date, '' FROM email_verifications
UNION ALL SELECT 'used_once', count(*), count(*) FILTER (WHERE expires_at < now()), min(expires_at)::date, '' FROM used_once
UNION ALL SELECT 'uploads', count(*), count(*) FILTER (WHERE expires_at < now()), min(expires_at)::date, '' FROM uploads;

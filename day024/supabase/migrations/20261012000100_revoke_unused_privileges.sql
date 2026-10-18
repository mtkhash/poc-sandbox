-- 「Automatically expose new tables」をオフにしても、外れるのは Data API で使う
-- SELECT / INSERT / UPDATE / DELETE だけで、TRUNCATE・REFERENCES・TRIGGER は
-- anon・authenticated・service_role に残っていた（information_schema.role_table_grants で確認）。
-- TRUNCATE にはRLSが効かない。Data API からは使えない操作だが、使わない権限は残さない。
-- service_role への days の権限は、使う時（ステップ7）に明示的に付ける。
revoke truncate, references, trigger on public.days from anon, authenticated, service_role;

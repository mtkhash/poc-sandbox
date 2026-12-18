-- Prisma のスキーマには CHECK 制約を書けないので、ここに手で書く（Prisma は CHECK を知らないまま。差分にも出ない）。
-- 手続きの zod でも確かめるが、Prisma を通らない書き込み（psql・別のプログラム）も止めるため DB にも置く（day21 と同じ考え方）
-- VARCHAR(n) は上限だけなので、空の文字列を止める。char_length は文字の数
ALTER TABLE "posts"
  ADD CONSTRAINT "posts_name_check" CHECK (char_length("name") BETWEEN 1 AND 30),
  ADD CONSTRAINT "posts_body_check" CHECK (char_length("body") BETWEEN 1 AND 500);

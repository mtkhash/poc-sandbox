-- day59 ステップ4 (b) 古い行を 1,000 行ずつ写す。1回ごとに COMMIT し、行のロックを長く持たない（DO の中の COMMIT は PG 11 から）
DO $$
DECLARE n int; i int := 0; t0 timestamptz := clock_timestamp(); t timestamptz;
BEGIN
  LOOP
    t := clock_timestamp();
    UPDATE posts SET body = text WHERE id IN (SELECT id FROM posts WHERE body IS NULL ORDER BY id LIMIT 1000);
    GET DIAGNOSTICS n = ROW_COUNT;
    EXIT WHEN n = 0;
    i := i + 1;
    RAISE NOTICE 'batch % rows % ms %', i, n, round(extract(epoch FROM clock_timestamp() - t) * 1000, 1);
    COMMIT;
  END LOOP;
  RAISE NOTICE 'backfill batches % total_ms %', i, round(extract(epoch FROM clock_timestamp() - t0) * 1000, 1);
END $$;

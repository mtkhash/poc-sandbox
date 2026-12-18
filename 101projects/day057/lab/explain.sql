-- day57 ステップ3: Go と同じタイムラインの SQL（pg/post.go の postSelect + Timeline）を PREPARE して EXPLAIN する。viewer = load0001、limit 20（+1）
\set viewer `echo "$VIEWER"`
PREPARE tl(uuid, uuid, int) AS
	SELECT p.id, p.body, p.created_at, u.name, u.display_name,
	  (SELECT count(*) FROM likes l WHERE l.post_id = p.id),
	  COALESCE(EXISTS (SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = $1), false),
	  (SELECT COALESCE(json_agg(json_build_object('id', up.id, 'owner', up.owner_id, 'ct', up.content_type, 'w', up.width, 'h', up.height) ORDER BY pm.position), '[]')
	     FROM post_media pm JOIN uploads up ON up.id = pm.upload_id WHERE pm.post_id = p.id)
	FROM posts p JOIN users u ON u.id = p.author_id
		WHERE (p.author_id = $1 OR p.author_id IN (
		  SELECT followee_id FROM follows WHERE follower_id = $1 AND status = 'accepted'))
		  AND ($2::uuid IS NULL OR p.id < $2)
		ORDER BY p.id DESC LIMIT $3;
EXECUTE tl(:'viewer', NULL, 21);
EXPLAIN (ANALYZE, BUFFERS) EXECUTE tl(:'viewer', NULL, 21);
EXPLAIN (ANALYZE, BUFFERS) EXECUTE tl(:'viewer', NULL, 21);

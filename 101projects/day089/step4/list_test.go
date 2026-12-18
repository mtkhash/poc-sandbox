// day89 ステップ4: タイムライン（20件といいねの数）を、集約で読む・SQL で数える（今の SNS）・持っている数を読む、で比べる。
// 複製の internal/social/internal/adapter/pg/ に置いて流す（run.sh）
package pg_test

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sns-api/internal/social/internal/adapter/pg"
	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type counter struct{ n atomic.Int64 }

func (c *counter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *counter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func counted(t *testing.T) (*pgxpool.Pool, *counter) {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	c := &counter{}
	cfg.ConnConfig.Tracer = c
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p, c
}

func must(t *testing.T, p *pgxpool.Pool, q string, args ...any) {
	t.Helper()
	if _, err := p.Exec(ctx, q, args...); err != nil {
		t.Fatal(err)
	}
}

// 読み方の違いだけを比べるため、絞り込み・書いた人・画像は今の SNS（post.go の postSelect と Timeline）と同じ形にする
const media = `(SELECT COALESCE(json_agg(json_build_object('id', up.id, 'owner', up.owner_id, 'ct', up.content_type, 'w', up.width, 'h', up.height) ORDER BY pm.position), '[]')
	FROM post_media pm JOIN uploads up ON up.id = pm.upload_id WHERE pm.post_id = p.id)`
const cols = `p.id, p.author_id, p.body, p.created_at, u.name, u.display_name`
const from = ` FROM posts p JOIN users u ON u.id = p.author_id
	WHERE (p.author_id = $1 OR p.author_id IN (SELECT followee_id FROM follows WHERE follower_id = $1 AND status = 'accepted'))
	AND (p.hidden_at IS NULL OR p.author_id = $1) ORDER BY p.id DESC LIMIT 21`

type liker struct {
	User uuid.UUID
	At   time.Time
}

// aggregate は、投稿といいねした人を丸ごと持つ（いいねの数・自分のいいねは Go で出す）
type aggregate struct {
	id, author       uuid.UUID
	body, name, disp string
	at               time.Time
	media            []byte
	likers           []liker
}

func (a *aggregate) likedBy(u uuid.UUID) bool {
	return slices.ContainsFunc(a.likers, func(l liker) bool { return l.User == u })
}

func aggregates(p *pgxpool.Pool, viewer uuid.UUID, batch bool) (sum int, err error) {
	rows, err := p.Query(ctx, `SELECT `+cols+`, `+media+from, viewer)
	if err != nil {
		return 0, err
	}
	as, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*aggregate, error) {
		var a aggregate
		return &a, r.Scan(&a.id, &a.author, &a.body, &a.at, &a.name, &a.disp, &a.media)
	})
	if err != nil {
		return 0, err
	}
	if batch {
		by := map[uuid.UUID]*aggregate{}
		ids := make([]uuid.UUID, len(as))
		for i, a := range as {
			ids[i], by[a.id] = a.id, a
		}
		rows, err := p.Query(ctx, `SELECT post_id, user_id, created_at FROM likes WHERE post_id = ANY($1)`, ids)
		if err != nil {
			return 0, err
		}
		var id uuid.UUID
		var l liker
		if _, err := pgx.ForEachRow(rows, []any{&id, &l.User, &l.At}, func() error { by[id].likers = append(by[id].likers, l); return nil }); err != nil {
			return 0, err
		}
	} else {
		for _, a := range as {
			rows, err := p.Query(ctx, `SELECT user_id, created_at FROM likes WHERE post_id = $1`, a.id)
			if err != nil {
				return 0, err
			}
			var l liker
			if _, err := pgx.ForEachRow(rows, []any{&l.User, &l.At}, func() error { a.likers = append(a.likers, l); return nil }); err != nil {
				return 0, err
			}
		}
	}
	for _, a := range as {
		sum += len(a.likers)
		a.likedBy(viewer)
	}
	return sum, nil
}

// seed は、likes 件ずつのいいねが付いた 40 投稿（10 人が 4 つずつ）と、その 10 人をフォローする人を作る。いいねは投稿をまたいでばらばらの順に入れる
func seed(t *testing.T, p *pgxpool.Pool, likes int) uuid.UUID {
	must(t, p, `DELETE FROM users WHERE name LIKE 'pgs%'`)
	must(t, p, `INSERT INTO users (name, display_name, password_hash, email) SELECT 'pgsL'||i, 'liker', 'x', 'pgsL'||i||'@example.test' FROM generate_series(1, $1::int) i`, likes)
	viewer, _ := mkUser(t, p, "v", false)
	for range 10 {
		a, _ := mkUser(t, p, "a", false)
		follow(t, p, viewer, a, "accepted")
		must(t, p, `INSERT INTO posts (author_id, body, like_count) SELECT $1, 'hello '||i, $2 FROM generate_series(1, 4) i`, a, likes)
	}
	must(t, p, `INSERT INTO likes (user_id, post_id) SELECT u.id, p.id FROM users u, posts p WHERE u.name LIKE 'pgsL%' ORDER BY random()`)
	return viewer
}

func sumOf(f func(context.Context, uuid.UUID, int, *uuid.UUID) ([]post.Post, error)) func(uuid.UUID) (int, error) {
	return func(v uuid.UUID) (n int, err error) {
		ps, err := f(ctx, v, 20, nil)
		for _, x := range ps {
			n += x.Likes.Count
		}
		return n, err
	}
}

func TestList(t *testing.T) {
	admin := pool(t)
	p, c := counted(t)
	posts := &pg.Post{Pool: p}
	ways := []struct {
		name string
		f    func(uuid.UUID) (int, error)
	}{
		{"A 集約（投稿ごとに引く）", func(v uuid.UUID) (int, error) { return aggregates(p, v, false) }},
		{"A' 集約（まとめて引く）", func(v uuid.UUID) (int, error) { return aggregates(p, v, true) }},
		{"B 今の SNS（SQL で数える）", sumOf(posts.Timeline)},
		{"C 数を持つ", sumOf(posts.TimelineStored)}, // B の count(*) を p.like_count に替えただけの物（run.sh が作る）
	}
	fmt.Println("| いいね/投稿 | VACUUM | 方式 | 問い合わせ | 中央値 | p95 | Go の確保 |\n|---|---|---|---|---|---|---|")
	for _, n := range []int{10, 1000, 10000} {
		viewer := seed(t, admin, n)
		for _, vac := range []bool{false, true} {
			if vac {
				must(t, admin, `VACUUM ANALYZE likes`)
				must(t, admin, `VACUUM ANALYZE posts`)
			} else {
				must(t, admin, `ANALYZE likes`)
				must(t, admin, `ANALYZE posts`)
			}
			rounds := 200
			if n == 10000 {
				rounds = 40
			}
			lat := make([][]time.Duration, len(ways))
			alloc := make([]uint64, len(ways))
			queries := make([]int64, len(ways))
			for r := range rounds + 10 {
				for i, w := range ways { // 方式を1回ずつ回す（時間とともに変わる影響を均す）
					var m0, m1 runtime.MemStats
					runtime.ReadMemStats(&m0)
					q0, t0 := c.n.Load(), time.Now()
					sum, err := w.f(viewer)
					d := time.Since(t0)
					runtime.ReadMemStats(&m1)
					if err != nil || sum != 21*n {
						t.Fatalf("%s: 数 %d（%d のはず） %v", w.name, sum, 21*n, err)
					}
					if r < 10 {
						continue
					}
					lat[i] = append(lat[i], d)
					alloc[i] += m1.TotalAlloc - m0.TotalAlloc
					queries[i] = c.n.Load() - q0
				}
			}
			for i, w := range ways {
				slices.Sort(lat[i])
				fmt.Printf("| %d | %v | %s | %d | %v | %v | %d KB |\n", n, vac, w.name, queries[i], lat[i][rounds/2].Round(time.Microsecond), lat[i][rounds*95/100].Round(time.Microsecond), alloc[i]/uint64(rounds)/1024)
			}
		}
		rows, _ := admin.Query(ctx, `EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF) SELECT p.id, (SELECT count(*) FROM likes l WHERE l.post_id = p.id) FROM posts p ORDER BY p.id DESC LIMIT 21`)
		plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range plan {
			if strings.Contains(l, "likes") || strings.Contains(l, "Heap Fetches") || strings.Contains(l, "Execution") {
				fmt.Printf("| 計画 %d | %s |\n", n, strings.TrimSpace(l))
			}
		}
	}
}

func likeStored(p *pgxpool.Pool) func(u, id uuid.UUID) error {
	return func(u, id uuid.UUID) error {
		var author uuid.UUID // 見えるかの確かめ。今の SNS の Like と同じ回数だけ DB に行く
		if err := p.QueryRow(ctx, `SELECT u.id FROM posts p JOIN users u ON u.id = p.author_id WHERE p.id = $1`, id).Scan(&author); err != nil {
			return err
		}
		_, err := p.Exec(ctx, `WITH i AS (INSERT INTO likes (user_id, post_id) VALUES ($1, $2) ON CONFLICT DO NOTHING RETURNING 1)
			UPDATE posts SET like_count = like_count + 1 WHERE id = $2 AND EXISTS (SELECT 1 FROM i)`, u, id)
		return err
	}
}

func TestLike(t *testing.T) {
	p := pool(t)
	warm4(p)
	posts := &pg.Post{Pool: p}
	ways := []struct {
		name string
		f    func(u, id uuid.UUID) error
	}{
		{"B 今の SNS（likes だけ）", func(u, id uuid.UUID) error { _, err := posts.Like(ctx, u, id, true); return err }},
		{"C 数を持つ（＋posts を更新）", likeStored(p)},
	}
	const n, par = 4000, 16
	fmt.Println("| いいね 16 並列で 4000 件 | 方式 | 回 | 全体 | 中央値 | p99 | 数のずれ |\n|---|---|---|---|---|---|---|")
	for round := range 3 {
		for _, spread := range []bool{false, true} {
			for _, w := range ways {
				must(t, p, `DELETE FROM users WHERE name LIKE 'pgs%'`)
				must(t, p, `INSERT INTO users (name, display_name, password_hash, email) SELECT 'pgsL'||i, 'liker', 'x', 'pgsL'||i||'@example.test' FROM generate_series(1, $1::int) i`, n)
				a, _ := mkUser(t, p, "a", false)
				must(t, p, `INSERT INTO posts (author_id, body) SELECT $1, 'hello' FROM generate_series(1, $2::int)`, a, n)
				us, _ := pgx.CollectRows(q(t, p, `SELECT id FROM users WHERE name LIKE 'pgsL%'`), pgx.RowTo[uuid.UUID])
				ps, _ := pgx.CollectRows(q(t, p, `SELECT id FROM posts WHERE author_id = $1`, a), pgx.RowTo[uuid.UUID])
				must(t, p, `VACUUM ANALYZE posts`)
				must(t, p, `VACUUM ANALYZE likes`)
				lat := make([]time.Duration, n)
				var next atomic.Int64
				var wg sync.WaitGroup
				t0 := time.Now()
				for range par {
					wg.Go(func() {
						for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
							id := ps[0]
							if spread {
								id = ps[i]
							}
							s := time.Now()
							if err := w.f(us[i], id); err != nil {
								t.Error(err)
							}
							lat[i] = time.Since(s)
						}
					})
				}
				wg.Wait()
				all := time.Since(t0)
				slices.Sort(lat)
				drift := "—"
				if strings.HasPrefix(w.name, "C") {
					var d int
					if err := p.QueryRow(ctx, `SELECT COALESCE(sum(like_count), 0) - (SELECT count(*) FROM likes) FROM posts`).Scan(&d); err != nil {
						t.Fatal(err)
					}
					drift = fmt.Sprint(d)
				}
				to := "同じ投稿"
				if spread {
					to = "別々の投稿"
				}
				fmt.Printf("| %s | %s | %d | %v | %v | %v | %s |\n", to, w.name, round+1, all.Round(time.Millisecond), lat[n/2].Round(time.Microsecond), lat[n*99/100].Round(time.Microsecond), drift)
			}
		}
	}
}

// TestDrift は、いいねした人が退会した時に、持っている数がずれるかを見る（likes の行は ON DELETE CASCADE で消える）
func TestDrift(t *testing.T) {
	p := pool(t)
	a, _ := mkUser(t, p, "a", false)
	var id uuid.UUID
	if err := p.QueryRow(ctx, `INSERT INTO posts (author_id, body) VALUES ($1, 'hello') RETURNING id`, a).Scan(&id); err != nil {
		t.Fatal(err)
	}
	like := likeStored(p)
	for range 10 {
		u, _ := mkUser(t, p, "d", false)
		for range 2 { // 2回押しても 1 のまま
			if err := like(u, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	show := func(when string) {
		var kept, real int
		if err := p.QueryRow(ctx, `SELECT like_count, (SELECT count(*) FROM likes WHERE post_id = p.id) FROM posts p WHERE id = $1`, id).Scan(&kept, &real); err != nil {
			t.Fatal(err)
		}
		fmt.Printf("| 退会 | %s | 持っている数 %d | 本当の数 %d |\n", when, kept, real)
	}
	show("前")
	must(t, p, `DELETE FROM users WHERE id IN (SELECT user_id FROM likes WHERE post_id = $1 LIMIT 3)`, id)
	show("3人が退会した後")
}

func q(t *testing.T, p *pgxpool.Pool, s string, args ...any) pgx.Rows {
	t.Helper()
	r, err := p.Query(ctx, s, args...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func warm4(p *pgxpool.Pool) {
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { _, _ = p.Exec(ctx, `SELECT pg_sleep(0.05)`) })
	}
	wg.Wait()
}

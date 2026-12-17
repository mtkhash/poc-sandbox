package pg_test

// 本物の PostgreSQL に対するテスト（day35）。core のテストの偽物では確かめられない、SQL の中の決まりを見る:
// 見える範囲（鍵アカウント）・トランザクションの巻き戻し・同じリンクの同時使用・止めた記録のコミット。
// TEST_DATABASE_URL がなければ飛ばす。手元では、products/sns で `docker compose up -d db` のあと
//   TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns go test ./internal/account/internal/adapter/pg/ ./internal/social/internal/adapter/pg/
// 作る利用者の名前は pgs で始まり、終わりに消す（外部キーの ON DELETE CASCADE で、投稿・フォローなども消える）

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/adapter/pg"
	"sns-api/internal/social/internal/core/ai"
	corefollow "sns-api/internal/social/internal/core/follow"
	"sns-api/internal/social/internal/core/post"
	"sns-api/internal/social/internal/core/user"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ctx = context.Background()

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL がないので飛ばす")
	}
	p, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = p.Exec(ctx, `DELETE FROM users WHERE name LIKE 'pgs%'`)
		p.Close()
	})
	return p
}

// rolePool は、テストする側（pg の口）が使う接続。TEST_SOCIAL_DATABASE_URL があれば、そのモジュールのロールで繋ぐ（day36 ステップ3。権限が足りるかを見る）。
// なければ、準備と同じ superuser の接続を使う。準備（mkUser など）は、どちらでも superuser の p を使う
func rolePool(t *testing.T, admin *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_SOCIAL_DATABASE_URL")
	if url == "" {
		return admin
	}
	p, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func mkUser(t *testing.T, p *pgxpool.Pool, prefix string, private bool) (id uuid.UUID, name string) {
	t.Helper()
	name = "pgs" + prefix + uuid.NewString()[:8]
	email := name + "@example.test"
	if err := p.QueryRow(ctx, `INSERT INTO users (name, display_name, password_hash, is_private, email) VALUES ($1, $1, 'x', $2, $3) RETURNING id`, name, private, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id, name
}

func follow(t *testing.T, p *pgxpool.Pool, from, to uuid.UUID, status string) {
	t.Helper()
	if _, err := p.Exec(ctx, `INSERT INTO follows (follower_id, followee_id, status) VALUES ($1, $2, $3)`, from, to, status); err != nil {
		t.Fatal(err)
	}
}

// 鍵アカウント bob の投稿が、誰に見えるか。見える範囲の決まり（canSeeSQL）は、読む側のどの口でも同じ答えになる
func TestPrivateAccountPostsAreVisibleOnlyToAcceptedFollowersAndSelf(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	bob, bobName := mkUser(t, p, "bob", true)
	follower, _ := mkUser(t, p, "fol", false)
	pending, _ := mkUser(t, p, "pen", false)
	stranger, _ := mkUser(t, p, "str", false)
	follow(t, p, follower, bob, "accepted")
	follow(t, p, pending, bob, "pending")
	posts := &pg.Post{Pool: mp}
	created, err := posts.Create(ctx, bob, "private harbor note", nil, post.Moderation{Verdict: "ok"}, post.Request{})
	if err != nil {
		t.Fatal(err)
	}
	search := &pg.AIPosts{Pool: mp}

	cases := []struct {
		who     string
		viewer  *uuid.UUID
		visible bool
	}{
		{"本人", &bob, true}, {"承認済みのフォロワー", &follower, true},
		{"承認待ち", &pending, false}, {"他人", &stranger, false}, {"ログインなし", nil, false},
	}
	for _, c := range cases {
		_, getErr := posts.Get(ctx, c.viewer, created.ID)
		if got := getErr == nil; got != c.visible {
			t.Errorf("%s: Get が見える=%v のはず %v", c.who, c.visible, getErr)
		}
		if _, authorErr := posts.Author(ctx, c.viewer, created.ID); (authorErr == nil) != c.visible {
			t.Errorf("%s: Author が見える=%v のはず", c.who, c.visible)
		}
		parts, _ := posts.LikeParts(ctx, c.viewer, []uuid.UUID{created.ID})
		if (len(parts) == 1) != c.visible {
			t.Errorf("%s: LikeParts %d 件", c.who, len(parts))
		}
		_, canSee, _ := posts.Visibility(ctx, c.viewer, bobName)
		if canSee != c.visible {
			t.Errorf("%s: Visibility %v", c.who, canSee)
		}
		prof, _ := (&pg.User{Pool: mp}).Profile(ctx, c.viewer, bobName)
		if prof.CanSeePosts != c.visible {
			t.Errorf("%s: Profile.CanSeePosts %v", c.who, prof.CanSeePosts)
		}
		if c.viewer != nil { // いいねとAIの検索は、ログインしている人だけ
			if _, likeErr := posts.Like(ctx, *c.viewer, created.ID, true); (likeErr == nil) != c.visible {
				t.Errorf("%s: Like が通る=%v のはず %v", c.who, c.visible, likeErr)
			}
			found, _ := search.Search(ctx, *c.viewer, "harbor note", bobName, 20)
			if (len(found) == 1) != c.visible {
				t.Errorf("%s: AI の検索 %d 件（見えない投稿をモデルに渡してはいけない）", c.who, len(found))
			}
		}
	}
	// タイムラインは「自分と承認済みのフォロー先」だけ
	if tl, _ := posts.Timeline(ctx, follower, 20, nil); len(tl) != 1 {
		t.Errorf("フォロワーのタイムライン: %d 件", len(tl))
	}
	if tl, _ := posts.Timeline(ctx, pending, 20, nil); len(tl) != 0 {
		t.Errorf("承認待ちのタイムライン: %d 件", len(tl))
	}
}

func TestOpeningAnAccountAcceptsPendingFollowersInOneTransaction(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	bob, _ := mkUser(t, p, "bob", true)
	fan, _ := mkUser(t, p, "fan", false)
	follow(t, p, fan, bob, "pending")
	svc := &user.Service{Users: &pg.User{Pool: mp}, Notify: nopNotify{}}
	off := false
	if _, err := svc.Update(ctx, callerOf(bob, "x"), user.Update{IsPrivate: &off}); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := p.QueryRow(ctx, `SELECT status FROM follows WHERE follower_id = $1 AND followee_id = $2`, fan, bob).Scan(&status); err != nil || status != "accepted" {
		t.Fatalf("承認待ちが承認済みになっていない: %q %v", status, err)
	}
}

// 鍵を外している途中（まだ確定していない）にフォローが来ても、公開アカウントに承認待ちを残さない（day89 ステップ3）。
// 鍵を外す側が「承認待ちを承認する」まで済ませて確定する前に、フォローを始める。行を押さえずに読むと、古い「鍵あり」で pending を入れてしまう
func TestFollowDuringOpeningLeavesNoPendingRequest(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	bob, bobName := mkUser(t, p, "bob", true)
	fan, fanName := mkUser(t, p, "fan", false)
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, q := range []string{`UPDATE users SET is_private = false WHERE id = $1`, `UPDATE follows SET status = 'accepted' WHERE followee_id = $1 AND status = 'pending'`} {
		if _, err := tx.Exec(ctx, q, bob); err != nil {
			t.Fatal(err)
		}
	}
	svc := &corefollow.Service{Follows: &pg.Follow{Pool: mp}, Notify: nopNotify{}}
	done := make(chan error, 1)
	go func() {
		_, err := svc.Follow(ctx, callerOf(fan, fanName), bobName)
		done <- err
	}()
	select { // 押さえていれば確定を待つ。待たないなら、ここで終わる
	case err := <-done:
		done <- err
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var status string
	if err := p.QueryRow(ctx, `SELECT status FROM follows WHERE follower_id = $1 AND followee_id = $2`, fan, bob).Scan(&status); err != nil || status != "accepted" {
		t.Fatalf("公開アカウントに承認待ちが残った: %q %v", status, err)
	}
}

type nopNotify struct{}

var _ ai.Posts = (*pg.AIPosts)(nil)

func callerOf(id uuid.UUID, name string) caller.Caller { return caller.Caller{ID: id, Name: name} }

func (nopNotify) Invalidate(context.Context, []string, []string) {}

// 判定し直して block になった投稿は隠れ、書いた本人にだけ出る（day67 ステップ3）。2回目の Save は書かない（先に書いた台だけ）
func TestRecheckedBlockHidesPostFromOthers(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	alice, aliceName := mkUser(t, p, "ali", false)
	fol, _ := mkUser(t, p, "fol", false)
	follow(t, p, fol, alice, "accepted")
	posts := &pg.Post{Pool: mp}
	created, err := posts.Create(ctx, alice, "unchecked harbor rant", nil, post.Moderation{Verdict: "unchecked"}, post.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if tl, _ := posts.Timeline(ctx, fol, 20, nil); len(tl) != 1 {
		t.Fatalf("判定の前は見える: %d 件", len(tl))
	}
	saved, err := posts.Save(ctx, created.ID, post.Moderation{Verdict: "block", Reason: "攻撃です"})
	if err != nil || !saved {
		t.Fatalf("Save: %v %v", saved, err)
	}
	if again, _ := posts.Save(ctx, created.ID, post.Moderation{Verdict: "ok"}); again {
		t.Fatal("unchecked でなくなった行を書き換えた")
	}
	if tl, _ := posts.Timeline(ctx, fol, 20, nil); len(tl) != 0 {
		t.Errorf("フォロワーのタイムライン: %d 件", len(tl))
	}
	if _, err := posts.Get(ctx, nil, created.ID); err == nil {
		t.Error("ログインなしで見えた")
	}
	if found, _ := (&pg.AIPosts{Pool: mp}).Search(ctx, fol, "harbor", aliceName, 20); len(found) != 0 {
		t.Errorf("AI の検索に出た: %d 件", len(found))
	}
	if own, _ := posts.UserPosts(ctx, &alice, alice, 20, nil); len(own) != 1 {
		t.Errorf("本人には出る: %d 件", len(own))
	}
}

// 人の確認（day67 ステップ5）: review は待ち行列に出て、決めたら出なくなる。隠す → 残すの順に決めると、記録は2つで、戻る
func TestReviewDecideHidesAndRestores(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	bob, _ := mkUser(t, p, "bob", false)
	mod, _ := mkUser(t, p, "mod", false)
	created, err := (&pg.Post{Pool: mp}).Create(ctx, bob, "borderline harbor joke", nil, post.Moderation{Verdict: "review"}, post.Request{})
	if err != nil {
		t.Fatal(err)
	}
	r := &pg.Review{Pool: mp}
	inQueue := func() bool {
		items, err := r.Queue(ctx, 1000, 5)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if it.PostID == created.ID {
				return it.Body == "borderline harbor joke"
			}
		}
		return false
	}
	if !inQueue() {
		t.Fatal("review が待ち行列に出ない")
	}
	if _, err := r.Decide(ctx, mod, created.ID, true, "名指し"); err != nil {
		t.Fatal(err)
	}
	if _, err := (&pg.Post{Pool: mp}).Get(ctx, nil, created.ID); err == nil {
		t.Error("隠した投稿が見えた")
	}
	if _, err := r.Decide(ctx, mod, created.ID, false, "冗談の範囲"); err != nil {
		t.Fatal(err)
	}
	if _, err := (&pg.Post{Pool: mp}).Get(ctx, nil, created.ID); err != nil {
		t.Errorf("戻した投稿が見えない: %v", err)
	}
	var n int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM moderation_decisions WHERE post_id = $1`, created.ID).Scan(&n)
	if n != 2 || inQueue() {
		t.Errorf("記録 %d 件・待ち行列に残る %v", n, inQueue())
	}
	if _, err := r.Decide(ctx, mod, uuid.New(), true, ""); err == nil {
		t.Error("ない投稿に決められた")
	}
}

// 同じ鍵で同時に 8 本送っても、投稿は 1 つで、8 本とも同じ投稿を返す。中身が違えば ErrKeyReused（day81 ステップ4）
func TestCreateWithTheSameKeyConcurrentlyMakesOnePost(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	alice, _ := mkUser(t, p, "idem", false)
	posts := &pg.Post{Pool: mp}
	req := post.Request{Key: "k-" + uuid.NewString(), Fingerprint: []byte("fp")}
	ids := make(chan uuid.UUID, 8)
	errs := make(chan error, 8)
	for range 8 {
		go func() {
			got, err := posts.Create(ctx, alice, "once", nil, post.Moderation{Verdict: "ok"}, req)
			ids <- got.ID
			errs <- err
		}()
	}
	seen := map[uuid.UUID]bool{}
	for range 8 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		seen[<-ids] = true
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM posts WHERE author_id = $1`, alice).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || n != 1 {
		t.Fatalf("返した投稿 %d 種類・表に %d 件", len(seen), n)
	}
	if _, err := posts.Create(ctx, alice, "other", nil, post.Moderation{Verdict: "ok"}, post.Request{Key: req.Key, Fingerprint: []byte("fp2")}); !errors.Is(err, post.ErrKeyReused) {
		t.Fatalf("中身が違う: %v", err)
	}
}

// 投稿に付けられるのは、自分の、まだ付けていない画像だけ（day91 ステップ5）。他人の画像を付けられると、鍵アカウントの画像の URL が付けた人に渡る。
// 断った時は、投稿も残らない
func TestOnlyOwnUnusedMediaCanBeAttached(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	alice, _ := mkUser(t, p, "ali", true)
	bob, _ := mkUser(t, p, "bob", false)
	img := uuid.New()
	if _, err := p.Exec(ctx, `INSERT INTO uploads (id, owner_id, size, state, content_type, width, height, expires_at) VALUES ($1, $2, 10, 'ready', 'image/png', 3, 2, now())`, img, alice); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.Exec(ctx, `DELETE FROM post_media WHERE upload_id = $1`, img) }) // 利用者を消す前に外す（外部キーが CASCADE でない）
	posts := &pg.Post{Pool: mp}
	attach := func(who uuid.UUID) (post.Post, error) {
		return posts.Create(ctx, who, "harbor photo", []uuid.UUID{img}, post.Moderation{Verdict: "ok"}, post.Request{})
	}
	if _, err := attach(bob); !errors.Is(err, post.ErrMediaUnusable) {
		t.Errorf("他人の画像: %v", err)
	}
	if got, err := attach(alice); err != nil || len(got.Media) != 1 {
		t.Errorf("自分の画像: %+v %v", got.Media, err)
	}
	if _, err := attach(alice); !errors.Is(err, post.ErrMediaInUse) {
		t.Errorf("もう付けた画像: %v", err)
	}
	if _, err := attach(bob); !errors.Is(err, post.ErrMediaUnusable) {
		t.Errorf("他人の、もう付いた画像（付いていることも教えない）: %v", err)
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM posts WHERE author_id = ANY($1)`, []uuid.UUID{alice, bob}).Scan(&n); err != nil || n != 1 {
		t.Errorf("残った投稿 %d 件（1 件のはず）%v", n, err)
	}
}

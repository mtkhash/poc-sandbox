package pg_test

// 本物の PostgreSQL に対するテスト（day35）。core のテストの偽物では確かめられない、SQL の中の決まりを見る:
// 見える範囲（鍵アカウント）・トランザクションの巻き戻し・同じリンクの同時使用・止めた記録のコミット。
// TEST_DATABASE_URL がなければ飛ばす。手元では、products/sns で `docker compose up -d db` のあと
//   TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns go test ./internal/adapter/pg/
// 作る利用者の名前は pgt で始まり、終わりに消す（外部キーの ON DELETE CASCADE で、投稿・フォローなども消える）

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"sns-api/internal/adapter/pg"
	"sns-api/internal/core/account"
	"sns-api/internal/core/ai"
	"sns-api/internal/core/caller"
	"sns-api/internal/core/post"
	"sns-api/internal/core/reset"
	"sns-api/internal/core/token"
	"sns-api/internal/core/user"
	"sns-api/internal/fake"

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
		_, _ = p.Exec(ctx, `DELETE FROM users WHERE name LIKE 'pgt%'`)
		p.Close()
	})
	return p
}

func mkUser(t *testing.T, p *pgxpool.Pool, prefix string, private bool) (id uuid.UUID, name string) {
	t.Helper()
	name = "pgt" + prefix + uuid.NewString()[:8]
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
	bob, bobName := mkUser(t, p, "bob", true)
	follower, _ := mkUser(t, p, "fol", false)
	pending, _ := mkUser(t, p, "pen", false)
	stranger, _ := mkUser(t, p, "str", false)
	follow(t, p, follower, bob, "accepted")
	follow(t, p, pending, bob, "pending")
	posts := &pg.Post{Pool: p}
	created, err := posts.Create(ctx, bob, "private harbor note", post.Moderation{Verdict: "ok"})
	if err != nil {
		t.Fatal(err)
	}
	search := &pg.AIPosts{Pool: p}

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
		prof, _ := (&pg.User{Pool: p}).Profile(ctx, c.viewer, bobName)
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
	bob, _ := mkUser(t, p, "bob", true)
	fan, _ := mkUser(t, p, "fan", false)
	follow(t, p, fan, bob, "pending")
	svc := &user.Service{Users: &pg.User{Pool: p}, Notify: nopNotify{}}
	off := false
	if _, err := svc.Update(ctx, callerOf(bob, "x"), user.Update{IsPrivate: &off}); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := p.QueryRow(ctx, `SELECT status FROM follows WHERE follower_id = $1 AND followee_id = $2`, fan, bob).Scan(&status); err != nil || status != "accepted" {
		t.Fatalf("承認待ちが承認済みになっていない: %q %v", status, err)
	}
}

// resetFailing は、リセットの途中（API キーを止める所）で失敗させる。巻き戻されるかを見る
type resetFailing struct{ *pg.Reset }

func (r resetFailing) Atomically(ctx context.Context, f func(reset.Tx) error) error {
	return r.Reset.Atomically(ctx, func(tx reset.Tx) error { return f(failingTx{tx}) })
}

type failingTx struct{ reset.Tx }

func (failingTx) RevokeAPIKeys(uuid.UUID, time.Time) (int64, error) { return 0, errors.New("boom") }

type plain struct{}

func (plain) Hash(pw string) (string, error) { return "newhash:" + pw, nil }

func newReset(users reset.Users) *reset.Service {
	return &reset.Service{Users: users, Mail: &fake.Mails{}, Passwords: plain{}, Limiter: fake.NewLimiter(100), Clock: sysClock{}, AppURL: "http://app.test", Async: func(f func()) { f() }}
}

type sysClock struct{}

func (sysClock) Now() time.Time { return time.Now() }

func seedReset(t *testing.T, p *pgxpool.Pool, userID uuid.UUID) string {
	t.Helper()
	tok, hash := token.New()
	if _, err := p.Exec(ctx, `INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, now() + interval '30 minutes')`, hash, userID); err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestResetRollsBackEverythingWhenAStepFails(t *testing.T) {
	p := pool(t)
	id, _ := mkUser(t, p, "rb", false)
	tok := seedReset(t, p, id)
	svc := newReset(resetFailing{&pg.Reset{Pool: p}})
	if _, err := svc.Confirm(ctx, tok, "new-password-1234"); err == nil {
		t.Fatal("途中の失敗がエラーにならなかった")
	}
	var hash string
	var gen int
	var used bool
	if err := p.QueryRow(ctx, `SELECT password_hash, token_generation, (SELECT used_at IS NOT NULL FROM password_resets WHERE user_id = $1) FROM users WHERE id = $1`, id).Scan(&hash, &gen, &used); err != nil {
		t.Fatal(err)
	}
	if hash != "x" || gen != 0 || used {
		t.Fatalf("巻き戻っていない: hash=%q gen=%d used=%v", hash, gen, used)
	}
	// 失敗のあとでも、同じリンクはまだ使える
	good := newReset(&pg.Reset{Pool: p})
	if res, err := good.Confirm(ctx, tok, "new-password-1234"); err != nil || res.Outcome != reset.OK {
		t.Fatalf("やり直し: %+v %v", res, err)
	}
}

func TestTheSameResetLinkWorksOnceEvenWhenSentConcurrently(t *testing.T) {
	p := pool(t)
	id, _ := mkUser(t, p, "cc", false)
	tok := seedReset(t, p, id)
	svc := newReset(&pg.Reset{Pool: p})
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res, err := svc.Confirm(ctx, tok, "new-password-1234"); err == nil && res.Outcome == reset.OK {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	var gen int
	_ = p.QueryRow(ctx, `SELECT token_generation FROM users WHERE id = $1`, id).Scan(&gen)
	if ok != 1 || gen != 1 {
		t.Fatalf("成功 %d 回・世代 %d（1回・1のはず）", ok, gen)
	}
}

type stubTokens struct{}

func (stubTokens) Access(u account.User, gen int) (string, error) { return "a", nil }
func (stubTokens) Device(string) (string, error)                  { return "d", nil }
func (stubTokens) Trusted(*string, string) bool                   { return false }
func (stubTokens) AccessTTL() time.Duration                       { return time.Minute }

type noPasswords struct{}

func (noPasswords) Hash(string) (string, error) { return "", nil }
func (noPasswords) Check(context.Context, string, string) (account.User, bool, error) {
	return account.User{}, false, nil
}

type allow struct{}

func (allow) Allow(context.Context, string, string, bool) (time.Duration, error) { return 0, nil }

// 使用済みのリフレッシュトークンの再利用は、鎖ごと止める。断る応答でも、止めた記録はコミットされる（エラーで巻き戻さない）
func TestReusingARefreshTokenStopsTheChainAndKeepsTheRecord(t *testing.T) {
	p := pool(t)
	id, name := mkUser(t, p, "rt", false)
	svc := &account.Service{Users: &pg.Account{Pool: p}, Sessions: &pg.Sessions{Pool: p}, Passwords: noPasswords{}, Limiter: allow{}, Tokens: stubTokens{}, Clock: sysClock{}, RefreshTTL: time.Hour}
	first, err := svc.Session(ctx, account.User{ID: id, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Refresh(ctx, first.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, first.Refresh); !errors.Is(err, account.ErrRefreshInvalid) {
		t.Fatalf("再利用: %v", err)
	}
	var revoked int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NOT NULL`, id).Scan(&revoked); err != nil || revoked != 2 {
		t.Fatalf("止まった行: %d %v（2のはず。断る応答で巻き戻っていないこと）", revoked, err)
	}
	if _, err := svc.Refresh(ctx, second.Refresh); !errors.Is(err, account.ErrRefreshInvalid) {
		t.Fatalf("新しい方も止まっているはず: %v", err)
	}
}

type nopNotify struct{}

func (nopNotify) Invalidate(context.Context, []string, []string) {}

var _ ai.Posts = (*pg.AIPosts)(nil)

func callerOf(id uuid.UUID, name string) caller.Caller { return caller.Caller{ID: id, Name: name} }

// 同じリフレッシュトークンを同時に替えさせても、通るのは1つだけ（行のロック）。ロックがないと、2つとも「未使用」を読んで両方通る。
// 合図で一斉に始め、何回かくり返す（1回だけだと、たまたま順番に動いてロックの有無が見えない）
func TestTheSameRefreshTokenCanBeReplacedOnlyOnce(t *testing.T) {
	p := pool(t)
	id, name := mkUser(t, p, "rc", false)
	svc := &account.Service{Users: &pg.Account{Pool: p}, Sessions: &pg.Sessions{Pool: p}, Passwords: noPasswords{}, Limiter: allow{}, Tokens: stubTokens{}, Clock: sysClock{}, RefreshTTL: time.Hour}
	for round := 0; round < 20; round++ {
		first, err := svc.Session(ctx, account.User{ID: id, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		ok := 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if _, err := svc.Refresh(ctx, first.Refresh); err == nil {
					mu.Lock()
					ok++
					mu.Unlock()
				}
			}()
		}
		close(start)
		wg.Wait()
		if ok != 1 {
			t.Fatalf("%d 回目: 同時に替えて通ったのは %d 回（1回のはず）", round+1, ok)
		}
	}
}

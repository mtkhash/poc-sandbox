package pg_test

// 本物の PostgreSQL に対するテスト（day35）。core のテストの偽物では確かめられない、SQL の中の決まりを見る:
// 見える範囲（鍵アカウント）・トランザクションの巻き戻し・同じリンクの同時使用・止めた記録のコミット。
// TEST_DATABASE_URL がなければ飛ばす。手元では、products/sns で `docker compose up -d db` のあと
//   TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns go test ./internal/account/internal/adapter/pg/ ./internal/social/internal/adapter/pg/
// 作る利用者の名前は pga で始まり、終わりに消す（外部キーの ON DELETE CASCADE で、投稿・フォローなども消える）

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"sns-api/internal/account/internal/adapter/pg"
	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/apikey"
	"sns-api/internal/account/internal/core/reset"
	"sns-api/internal/account/internal/core/token"
	"sns-api/internal/shared/caller"
	"sns-api/internal/shared/fake"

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
		_, _ = p.Exec(ctx, `DELETE FROM users WHERE name LIKE 'pga%'`)
		p.Close()
	})
	return p
}

// rolePool は、テストする側（pg の口）が使う接続。TEST_ACCOUNT_DATABASE_URL があれば、そのモジュールのロールで繋ぐ（day36 ステップ3。権限が足りるかを見る）。
// なければ、準備と同じ superuser の接続を使う。準備（mkUser など）は、どちらでも superuser の p を使う
func rolePool(t *testing.T, admin *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_ACCOUNT_DATABASE_URL")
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
	name = "pga" + prefix + uuid.NewString()[:8]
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
	mp := rolePool(t, p)
	id, _ := mkUser(t, p, "rb", false)
	tok := seedReset(t, p, id)
	svc := newReset(resetFailing{&pg.Reset{Pool: mp}})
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
	good := newReset(&pg.Reset{Pool: mp})
	if res, err := good.Confirm(ctx, tok, "new-password-1234"); err != nil || res.Outcome != reset.OK {
		t.Fatalf("やり直し: %+v %v", res, err)
	}
}

func TestTheSameResetLinkWorksOnceEvenWhenSentConcurrently(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	id, _ := mkUser(t, p, "cc", false)
	tok := seedReset(t, p, id)
	svc := newReset(&pg.Reset{Pool: mp})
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
func (stubTokens) Ticket(account.User) (string, error)            { return "t", nil }
func (stubTokens) ParseTicket(string) (account.User, bool)        { return account.User{}, false }
func (stubTokens) TicketTTL() time.Duration                       { return time.Minute }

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
	mp := rolePool(t, p)
	id, name := mkUser(t, p, "rt", false)
	svc := &account.Service{Users: &pg.Account{Pool: mp}, Sessions: &pg.Sessions{Pool: mp}, Passwords: noPasswords{}, Limiter: allow{}, Tokens: stubTokens{}, Clock: sysClock{}, RefreshTTL: time.Hour}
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

// 期限切れのリフレッシュトークンは、家系が全部期限切れの時だけ消える（day90 ステップ5）。生きている家系の古い行を消すと、使い回しに気づけなくなる
func TestSweepDeletesOnlyFullyExpiredRefreshFamilies(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	id, _ := mkUser(t, p, "sw", false)
	dead, live := uuid.New(), uuid.New()
	for _, r := range []struct {
		family uuid.UUID
		left   time.Duration
	}{{dead, -2 * time.Hour}, {dead, -time.Hour}, {live, -time.Hour}, {live, time.Hour}} {
		h := uuid.New()
		if _, err := p.Exec(ctx, `INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`, h[:], id, r.family, time.Now().Add(r.left)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := (&pg.Identity{Pool: mp}).SweepExpired(ctx); err != nil {
		t.Fatal(err)
	}
	for f, want := range map[uuid.UUID]int{dead: 0, live: 2} {
		var n int
		if err := p.QueryRow(ctx, `SELECT count(*) FROM refresh_tokens WHERE family = $1`, f).Scan(&n); err != nil || n != want {
			t.Fatalf("残った行: %d %v（%d のはず）", n, err, want)
		}
	}
}

// 同じリフレッシュトークンを同時に替えさせても、通るのは1つだけ（行のロック）。ロックがないと、2つとも「未使用」を読んで両方通る。
// 合図で一斉に始め、何回かくり返す（1回だけだと、たまたま順番に動いてロックの有無が見えない）
func TestTheSameRefreshTokenCanBeReplacedOnlyOnce(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	id, name := mkUser(t, p, "rc", false)
	svc := &account.Service{Users: &pg.Account{Pool: mp}, Sessions: &pg.Sessions{Pool: mp}, Passwords: noPasswords{}, Limiter: allow{}, Tokens: stubTokens{}, Clock: sysClock{}, RefreshTTL: time.Hour}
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

// 作り直し（day57 ステップ5）は、今の値が照合に使ったものの時だけ替える。間にパスワードが変わっていれば何もしない
func TestRehashOnlyReplacesTheHashItChecked(t *testing.T) {
	p := pool(t)
	mp := rolePool(t, p)
	id, _ := mkUser(t, p, "rh", false) // password_hash は 'x'
	a := &pg.Account{Pool: mp}
	if err := a.Rehash(ctx, id, "stale", "new"); err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := p.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, id).Scan(&hash); err != nil || hash != "x" {
		t.Fatalf("違う old で替わった: %q %v", hash, err)
	}
	if err := a.Rehash(ctx, id, "x", "new"); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, id).Scan(&hash); err != nil || hash != "new" {
		t.Fatalf("替わっていない: %q %v", hash, err)
	}
}

// API キーの決まりのうち、SQL の WHERE にあるもの（day89 ステップ5）。core のテストの偽物は同じ決まりを書き写しているだけで、
// SQL から持ち主や取り消し済みの条件が消えても通っていた
func TestAPIKeyIsOnlyForItsOwnerAndDiesWhenRevoked(t *testing.T) {
	p := pool(t)
	s := &apikey.Service{Keys: &pg.APIKey{Pool: rolePool(t, p)}}
	aliceID, aliceName := mkUser(t, p, "alice", false)
	bobID, bobName := mkUser(t, p, "bob", false)
	alice, bob := caller.Caller{ID: aliceID, Name: aliceName}, caller.Caller{ID: bobID, Name: bobName}
	k, secret, err := s.Create(ctx, alice, "script", []string{"write", "read"})
	if err != nil {
		t.Fatal(err)
	}
	if o, err := s.Authenticate(ctx, secret); err != nil || o.UserID != aliceID || o.KeyID != k.ID {
		t.Fatalf("持ち主が引けない: %+v %v", o, err)
	}
	if _, err := s.Authenticate(ctx, secret+"x"); !errors.Is(err, apikey.ErrInvalid) {
		t.Errorf("知らないキー: %v", err)
	}
	if list, err := s.List(ctx, bob); err != nil || len(list) != 0 {
		t.Errorf("他人のキーが見える: %d 件 %v", len(list), err)
	}
	if err := s.Revoke(ctx, bob, k.ID); !errors.Is(err, apikey.ErrNotFound) {
		t.Errorf("他人のキーの取り消し: %v", err)
	}
	if _, err := s.Authenticate(ctx, secret); err != nil {
		t.Errorf("他人が取り消そうとした後も使えるはず: %v", err)
	}
	if err := s.Revoke(ctx, alice, k.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, secret); !errors.Is(err, apikey.ErrInvalid) {
		t.Errorf("取り消したキーが使える: %v", err)
	}
}

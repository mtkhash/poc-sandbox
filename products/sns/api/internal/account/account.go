// Package account は、アカウントのモジュールの口（day36）。誰か（登録・ログイン・Google・API キー・パスワードのリセット・メールの確認）を持つ。
// 中身（core・adapter）は account/internal の下にあり、Go のコンパイラが、このパッケージの外からの import を止める。
// 外（package main）が使えるのは、ここで宣言した Deps・Module・型の別名だけ
package account

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"time"

	"sns-api/internal/account/internal/adapter/cimd"
	"sns-api/internal/account/internal/adapter/google"
	"sns-api/internal/account/internal/adapter/httpapi"
	"sns-api/internal/account/internal/adapter/oauthjwt"
	"sns-api/internal/account/internal/adapter/password"
	"sns-api/internal/account/internal/adapter/pg"
	"sns-api/internal/account/internal/adapter/secretbox"
	wa "sns-api/internal/account/internal/adapter/webauthn"
	coreaccount "sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/apikey"
	"sns-api/internal/account/internal/core/erasure"
	"sns-api/internal/account/internal/core/identity"
	"sns-api/internal/account/internal/core/mfa"
	"sns-api/internal/account/internal/core/oauth"
	"sns-api/internal/account/internal/core/passkey"
	"sns-api/internal/account/internal/core/reset"
	"sns-api/internal/account/internal/core/verify"
	"sns-api/internal/shared/datakey"
	"sns-api/internal/shared/httpenv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User・Tokens は、package main の JWT の部品（auth.go）が満たす口の型。中の定義は core にある
type (
	User   = coreaccount.User
	Tokens = coreaccount.Tokens
)

// Limiter は、回数の制限。trusted は端末の印があるか（名前ごとの上限を見ない）
type Limiter interface {
	Allow(ctx context.Context, key, ip string, trusted bool) (time.Duration, error)
}

type Mailer interface {
	Send(to, subject, body string) error
}

type Pwned interface {
	Count(ctx context.Context, password string) (int, error)
}

// Google は、Google でのログインの設定。Deps.Google が nil なら使わない
type Google struct {
	Issuer, ClientID string
	HTTP             *http.Client
}

// OAuth は、認可サーバーの設定（day68 ステップ2）。Deps.OAuth が nil なら使わない（窓口は 404）
type OAuth struct {
	Issuer       string   // 外から見える URL（http://localhost:8100）
	Resources    []string // トークンを出してよい宛先（MCP サーバーの URL）
	SigningKey   string   // ES256（P-256）の秘密鍵。PEM か DER の base64
	RefreshTTL   time.Duration
	LabAccessTTL time.Duration // 実験用（LAB_OAUTH_ACCESS_TTL。day68 ステップ4）。0 なら 10 分
	// LocalDocuments は LAB_OAUTH_CIMD_LOCAL。CIMD の文書を http・内側のアドレスからも取る（手元の試しだけ）
	LocalDocuments bool
	// トークンの交換（day68 ステップ3）。Exchangers が空なら交換を受けず、/v2 も OAuth のトークンを受けない
	Exchangers []Exchanger
	V2Audience string // /v2 が名乗る宛先（交換で出すトークンの aud）
}

// Exchanger は、交換を頼めるクライアント。Secret は平文で受け、ここで SHA-256 にして持つ
type Exchanger struct {
	ID, Secret string
	Resources  []string
}

// WebAuthn は、パスキーの設定。RPID はドメイン（localhost）、Origins は画面のオリジン（http://localhost:8100）
type WebAuthn struct {
	RPID    string
	Origins []string
}

type Deps struct {
	Pool       *pgxpool.Pool
	Env        httpenv.Env
	Tokens     Tokens
	Logins     Limiter // ログイン
	Mails      Limiter // メールを送る回数（リセットと確認で同じバケツ）
	Mail       Mailer
	Pwned      Pwned // nil なら照らさない
	Google     *Google
	AppURL     string
	RefreshTTL time.Duration
	WebAuthn   *WebAuthn // nil ならパスキーは使わない（day38）
	OAuth      *OAuth    // nil なら OAuth の認可サーバーは使わない（day68）
	TOTPKey    []byte    // 32 バイト。TOTP の秘密を暗号化する鍵（day38）。nil なら 2 段階認証は使わない
	// HashConcurrency は、同時にパスワードのハッシュを回す本数、HashWait は札を待つ上限（day57 ステップ6）。超えたら ErrHashBusy（503）
	HashConcurrency int
	HashWait        time.Duration
	// 退会した人の、ほかのモジュールの持ち物を消す口（day60 ステップ2。social の Erase）。attempt は、これまでに試した回数。
	// nil なら消す係を回さない（依頼は erasures に溜まる）。EraseEvery は係を回す間隔（受け付けた時にも起こす）
	EraseOthers func(ctx context.Context, userID uuid.UUID, name string, attempt int) error
	EraseEvery  time.Duration
	// Keys は、登録の時の表示名を暗号化する鍵（day60 ステップ3）。nil なら平文。Ledger は、消し終えた人の台帳の DB（nil なら使わない）
	Keys   *datakey.Keyring
	Ledger *pgxpool.Pool
}

// Module は、この機能の HTTP の口。server が埋め込んで、StrictServerInterface の該当の操作を満たす
type Module struct {
	keys                 *apikey.Service
	acct                 *pg.Account
	v2                   *v2Tokens // /v2 で OAuth のトークン（交換したもの）を確かめる（day68 ステップ3）。nil なら受けない
	*httpapi.ResetAPI              // パスワードのリセット
	*httpapi.VerifyAPI             // メールの確認と変更
	*httpapi.AccountAPI            // 登録・ログイン・リフレッシュトークン
	*httpapi.IdentityAPI           // Google でのログインとひも付け
	*httpapi.APIKeyAPI             // API キー
	*httpapi.MFAAPI                // 2 段階認証（day38）
	*httpapi.PasskeyAPI            // パスキー（day38）
	*httpapi.OAuthAPI              // OAuth の認可サーバー（day68）
}

// OAuthRoutes は、外のクライアントが呼ぶ OAuth の窓口（メタデータ・JWKS・token・register）を足す（day68 ステップ2）
func (m *Module) OAuthRoutes(mux *http.ServeMux) { m.OAuthAPI.Routes(mux) }

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// nameLimiter は、Limiter を、core の（key と IP で数える）Limiter として見せる。端末の印は使わない
type nameLimiter struct{ l Limiter }

func (n nameLimiter) Allow(ctx context.Context, key, ip string) (time.Duration, error) {
	return n.l.Allow(ctx, key, ip, false)
}

// startEmail は、登録の時に書かれたメールの確認を、verify で始める
type startEmail struct{ svc *verify.Service }

func (s startEmail) Start(ctx context.Context, u coreaccount.User, email, ip string) error {
	return s.svc.Start(ctx, verify.User{ID: u.ID, Name: u.Name}, email, ip)
}

// verifyPasswords は、パスワードの照合（account.Passwords）を verify.Passwords として見せる
type verifyPasswords struct{ p coreaccount.Passwords }

func (v verifyPasswords) Check(ctx context.Context, name, pw string) (verify.User, bool, error) {
	u, ok, err := v.p.Check(ctx, name, pw)
	return verify.User{ID: u.ID, Name: u.Name}, ok, err
}

// mfaPasswords・passkeyPasswords は、パスワードの照合を、再確認の口として見せる。パスワードのない人（Google だけで登録）は、
// 「違う」ではなく「ない」と分けて返す（day38 ステップ6。分けないと、正しい言葉を入れても「パスワードが違います」と出続ける）
type mfaPasswords struct {
	p      coreaccount.Passwords
	byName func(ctx context.Context, name string) (coreaccount.User, string, error)
}

func (m mfaPasswords) Check(ctx context.Context, name, pw string) (bool, error) {
	if _, hash, err := m.byName(ctx, name); err == nil && hash == "" {
		return false, mfa.ErrNoPassword
	}
	_, ok, err := m.p.Check(ctx, name, pw)
	return ok, err
}

type passkeyPasswords struct {
	p      coreaccount.Passwords
	byName func(ctx context.Context, name string) (coreaccount.User, string, error)
}

func (m passkeyPasswords) Check(ctx context.Context, name, pw string) (bool, error) {
	if _, hash, err := m.byName(ctx, name); err == nil && hash == "" {
		return false, passkey.ErrNoPassword
	}
	_, ok, err := m.p.Check(ctx, name, pw)
	return ok, err
}

// passkeySessions は、署名を確かめた利用者に、account でトークンの組を作る
type passkeySessions struct{ svc *coreaccount.Service }

func (l passkeySessions) Open(ctx context.Context, u passkey.User) (passkey.Tokens, error) {
	p, err := l.svc.Open(ctx, coreaccount.User{ID: u.ID, Name: u.Name})
	return passkey.Tokens{Access: p.Access, Refresh: p.Refresh, Device: p.Device, ExpiresIn: p.ExpiresIn}, err
}

// loginSessions は、Google でログインした利用者に、account で組を作る
type loginSessions struct{ svc *coreaccount.Service }

func (l loginSessions) Login(ctx context.Context, u identity.User) (identity.Tokens, error) {
	p, err := l.svc.Admit(ctx, coreaccount.User{ID: u.ID, Name: u.Name})
	var need *coreaccount.MFARequiredError
	if errors.As(err, &need) {
		return identity.Tokens{}, &identity.MFARequiredError{Ticket: need.Ticket, ExpiresIn: need.ExpiresIn}
	}
	return identity.Tokens{Access: p.Access, Refresh: p.Refresh, ExpiresIn: p.ExpiresIn}, err
}

func New(d Deps) (*Module, error) {
	pool := d.Pool
	// 使わない設定の口は nil のままにする（nil の具象型を入れると、nil でない口になる）
	var pwned interface {
		Count(ctx context.Context, password string) (int, error)
	}
	if d.Pwned != nil {
		pwned = d.Pwned
	}
	acct := &pg.Account{Pool: pool, Keys: d.Keys}
	// day57 ステップ5: argon2id。bcrypt の人はログインの時に作り直す。ステップ6: 同時に回す本数を絞る
	passwords := password.Hasher{ByName: acct.ByName, Rehash: acct.Rehash, Limit: password.NewLimit(d.HashConcurrency, d.HashWait)}
	mails := nameLimiter{d.Mails}

	resetSvc := &reset.Service{Users: &pg.Reset{Pool: pool}, Mail: d.Mail, Pwned: pwned, Passwords: passwords, Limiter: mails, Clock: systemClock{}, AppURL: d.AppURL}
	verifySvc := &verify.Service{Emails: &pg.Verify{Pool: pool}, Mail: d.Mail, Passwords: verifyPasswords{passwords}, MailLimit: mails, LoginLimit: nameLimiter{d.Logins},
		Clock: systemClock{}, AppURL: d.AppURL}
	accountSvc := &coreaccount.Service{Users: acct, Sessions: &pg.Sessions{Pool: pool}, Passwords: passwords, Pwned: pwned, Limiter: d.Logins,
		Tokens: d.Tokens, Emails: startEmail{verifySvc}, Clock: systemClock{}, RefreshTTL: d.RefreshTTL, Withdrawals: acct}
	identityPG := &pg.Identity{Pool: pool, Keys: d.Keys}
	// 退会した人を消す係（day60 ステップ2）。api を何台並べても、依頼の行を SKIP LOCKED で取り合う
	if d.EraseOthers != nil {
		others := d.EraseOthers
		er := erasure.New(&pg.Erasures{Pool: pool, Ledger: d.Ledger}, func(ctx context.Context, j erasure.Job) error { return others(ctx, j.UserID, j.Name, j.Attempts) })
		er.Sweep = identityPG.SweepUsed // 使用済みの nonce・jti の期限切れ（day60 ステップ5）
		accountSvc.AfterWithdraw = er.Kick
		go er.Run(context.Background(), cmp.Or(d.EraseEvery, 10*time.Second))
	}
	// 2 段階認証（day38）。鍵がなければ nil のまま（nil の *mfa.Service を口に入れると、nil でない口になる）
	var mfaSvc *mfa.Service
	if d.TOTPKey != nil {
		box, err := secretbox.New(d.TOTPKey)
		if err != nil {
			return nil, err
		}
		mfaSvc = &mfa.Service{Store: &pg.MFA{Pool: pool}, Box: box, Clock: systemClock{}, Issuer: "SNS", Skew: 1,
			Passwords: mfaPasswords{passwords, acct.ByName}, Limiter: nameLimiter{d.Logins}}
		accountSvc.MFA = mfaSvc
	}
	var passkeySvc *passkey.Service
	if w := d.WebAuthn; w != nil {
		cer, err := wa.New(w.RPID, "SNS", w.Origins)
		if err != nil {
			return nil, err
		}
		passkeySvc = &passkey.Service{Store: &pg.Passkey{Pool: pool}, Ceremony: cer, Passwords: passkeyPasswords{passwords, acct.ByName}, Limiter: nameLimiter{d.Logins},
			Sessions: passkeySessions{accountSvc}, Clock: systemClock{}}
	}
	identitySvc := &identity.Service{Users: identityPG, Sessions: loginSessions{accountSvc}}
	if g := d.Google; g != nil {
		identitySvc.IdP = google.New(g.Issuer, g.ClientID, g.HTTP)
	}
	verifyCaller := func(ctx context.Context) (verify.User, error) {
		c, err := d.Env.Caller(ctx)
		return verify.User{ID: c.ID, Name: c.Name}, err
	}
	keys := &apikey.Service{Keys: &pg.APIKey{Pool: pool}}
	mfaCaller := func(ctx context.Context) (mfa.User, error) {
		c, err := d.Env.Caller(ctx)
		return mfa.User{ID: c.ID, Name: c.Name}, err
	}
	passkeyCaller := func(ctx context.Context) (passkey.User, error) {
		c, err := d.Env.Caller(ctx)
		return passkey.User{ID: c.ID, Name: c.Name}, err
	}
	oauthAPI := &httpapi.OAuthAPI{Env: d.Env}
	var v2 *v2Tokens
	if o := d.OAuth; o != nil {
		sg, err := oauthjwt.ParseKey(o.SigningKey)
		if err != nil {
			return nil, err
		}
		st := &pg.OAuth{Pool: pool}
		ex := make([]oauth.Exchanger, 0, len(o.Exchangers))
		for _, e := range o.Exchangers {
			ex = append(ex, oauth.Exchanger{ID: e.ID, SecretHash: sha256.Sum256([]byte(e.Secret)), Resources: e.Resources})
		}
		bound := oauthjwt.Bound{Signer: sg, Issuer: o.Issuer}
		oauthAPI.Core = &oauth.Service{Issuer: o.Issuer, Resources: o.Resources, Documents: cimd.New(o.LocalDocuments), Registry: st, Store: st,
			Signer: sg, Clock: systemClock{}, AllowHTTPDocuments: o.LocalDocuments, RefreshTTL: cmp.Or(o.RefreshTTL, 30*24*time.Hour), LabAccessTTL: o.LabAccessTTL,
			Exchangers: ex, V2Audience: o.V2Audience, Verifier: bound}
		oauthAPI.JWKS = sg.JWKS()
		if len(ex) > 0 {
			v2 = &v2Tokens{verifier: bound, audience: o.V2Audience, users: st}
		}
	}
	return &Module{
		keys: keys, acct: acct, OAuthAPI: oauthAPI, v2: v2,
		PasskeyAPI:  &httpapi.PasskeyAPI{Core: passkeySvc, Caller: passkeyCaller, ClientIP: d.Env.ClientIP},
		MFAAPI:      &httpapi.MFAAPI{Core: mfaSvc, Login: accountSvc, Caller: mfaCaller, ClientIP: d.Env.ClientIP},
		ResetAPI:    &httpapi.ResetAPI{Core: resetSvc, ClientIP: d.Env.ClientIP},
		VerifyAPI:   &httpapi.VerifyAPI{Core: verifySvc, Caller: verifyCaller, ClientIP: d.Env.ClientIP},
		AccountAPI:  &httpapi.AccountAPI{Core: accountSvc, Env: d.Env},
		IdentityAPI: &httpapi.IdentityAPI{Core: identitySvc, Env: d.Env},
		APIKeyAPI:   &httpapi.APIKeyAPI{Core: keys, Env: d.Env},
	}, nil
}

// ---- 認証のミドルウェア（package main）が使う口。前は、main が api_keys と users.token_generation を直接引いていた（day36） ----

// APIKeyPrefix は、API キーの頭の印。JWT と見分ける
const APIKeyPrefix = apikey.Prefix

type KeyOwner = apikey.Owner

var (
	ErrKeyInvalid = apikey.ErrInvalid       // 取り消された・知らないキー
	ErrUserGone   = coreaccount.ErrNotFound // 利用者がいない（消された）
	ErrHashBusy   = coreaccount.ErrBusy     // パスワードのハッシュの席が埋まっている（day57 ステップ6）。503 と Retry-After
)

// AuthenticateKey は、API キー（sns_…）の持ち主を返す
func (m *Module) AuthenticateKey(ctx context.Context, raw string) (KeyOwner, error) {
	return m.keys.Authenticate(ctx, raw)
}

// TokenGeneration は、JWT の世代の確認に使う、利用者の今の世代
func (m *Module) TokenGeneration(ctx context.Context, userID uuid.UUID) (int, error) {
	gen, err := m.acct.Generation(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrUserGone
	}
	return gen, err
}

package main

// モジュールの組み立て（day36）。account と social は、internal の下に中身を持ち、package main からは口（Deps・Module）だけが見える。
// 認証のミドルウェア・回数の制限・計装は package main に残っている（機能ではなく、全部の操作にかかる所）。ここはその境目の薄い包み

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"time"

	"sns-api/internal/account"
	"sns-api/internal/adapter/hibp"
	"sns-api/internal/adapter/keystore"
	"sns-api/internal/adapter/mailfeedback"
	"sns-api/internal/adapter/nextjs"
	"sns-api/internal/adapter/smtp"
	"sns-api/internal/shared/caller"
	"sns-api/internal/shared/datakey"
	"sns-api/internal/shared/httpenv"
	"sns-api/internal/social"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// loginRate は、loginLimiter を account.Limiter として見せる。端末の印がある時は、名前ごとの上限を見ない
type loginRate struct{ l *loginLimiter }

func (r loginRate) Allow(ctx context.Context, name, ip string, trusted bool) (time.Duration, error) {
	return r.l.allow(ctx, name, ip, trusted)
}

// jwtTokens は、JWT でアクセストークンと端末の印を作る（auth.go）。認証のミドルウェアが同じ鍵で確かめる
type jwtTokens struct{ cfg authConfig }

func (j jwtTokens) Access(u account.User, generation int) (string, error) {
	return issueAccessToken(j.cfg, u.ID, u.Name, generation)
}
func (j jwtTokens) Device(name string) (string, error) { return issueDeviceToken(j.cfg, name) }
func (j jwtTokens) Trusted(device *string, name string) bool {
	return trustedDevice(j.cfg, device, name)
}
func (j jwtTokens) AccessTTL() time.Duration              { return j.cfg.accessTTL }
func (j jwtTokens) Ticket(u account.User) (string, error) { return issueTicket(j.cfg, u.ID, u.Name) }
func (j jwtTokens) ParseTicket(raw string) (account.User, bool) {
	id, name, ok := parseTicket(j.cfg, raw)
	return account.User{ID: id, Name: name}, ok
}
func (j jwtTokens) TicketTTL() time.Duration { return ticketTTL }

// callerOf は、リクエストを送った人（ログインしていなければエラー）。認証のミドルウェアが ctx に入れたもの
// deadlineOf は、ログインの印の期限（day56 ステップ2）。JWT の時だけ ok
func deadlineOf(ctx context.Context) (time.Time, bool) {
	p, ok := principalFrom(ctx)
	if !ok || p.exp.IsZero() {
		return time.Time{}, false
	}
	return p.exp, true
}

func callerOf(ctx context.Context) (caller.Caller, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return caller.Caller{}, err
	}
	return caller.Caller{ID: p.id, Name: p.name}, nil
}

// deps は、組み立てに要る部品（package main が持つもの）
type deps struct {
	accountPool *pgxpool.Pool // account のロールの接続
	socialPool  *pgxpool.Pool // social のロールの接続
	socialRead  *pgxpool.Pool // social の読み取りの接続（day58。replica。なければ nil）
	ledgerPool  *pgxpool.Pool // 消し終えた人の台帳（day60 ステップ3。なければ nil）
	keysPool    *pgxpool.Pool // 利用者ごとの鍵（day60 ステップ3。なければ nil）
	cfg         authConfig
	notify      *nextjs.Notifier
	pwned       *hibp.Checker   // 照らさない設定なら nil
	google      *account.Google // Google でのログインを使わない設定なら nil
	ai          social.AIConfig
	storage     social.StorageConfig
	spec        *openapi3.T
	rs          *redisBuckets
	fail        failMode
	logins      *loginLimiter
	events      social.EventsConfig
}

// features は、モジュールの組み立ての結果。server に埋め込む
type features struct {
	account *account.Module
	social  *social.Module
}

func newFeatures(d deps) (*features, error) {
	env := httpenv.Env{Caller: callerOf, Viewer: viewerID, ClientIP: clientIP, Deadline: deadlineOf}
	// メールを送る回数（day31 ステップ4・day32）。宛先ごとに続けて3回、その後は10分に1回。IP ごとに続けて10回、その後は1分に1回。リセットと確認で同じバケツ
	mails := newLoginLimiter("mail", time.Minute, 10, 10*time.Minute, 3, d.rs, d.fail)
	// 使わない設定の口は nil のままにする（nil の *hibp.Checker を入れると、nil でない口になる）
	var pwned account.Pwned
	if d.pwned != nil {
		pwned = d.pwned
	}
	// TOTP の秘密を暗号化する鍵（16進で64文字）。なければ 2 段階認証は使わない（day38）
	var totpKey []byte
	if h := os.Getenv("TOTP_KEY"); h != "" {
		k, err := hex.DecodeString(h)
		if err != nil || len(k) != 32 {
			return nil, errors.New("TOTP_KEY は16進で64文字（32バイト）にしてください")
		}
		totpKey = k
	}
	// パスキー（day38）。WEBAUTHN_RP_ID（ドメイン）と WEBAUTHN_ORIGINS（画面のオリジン。カンマ区切り）の両方があれば使う
	var webauthn *account.WebAuthn
	if id, origins := os.Getenv("WEBAUTHN_RP_ID"), os.Getenv("WEBAUTHN_ORIGINS"); id != "" && origins != "" {
		webauthn = &account.WebAuthn{RPID: id, Origins: strings.Split(origins, ",")}
	}
	// 利用者ごとの鍵（day60 ステップ3。暗号シュレッディング）。keys の DB と DATA_KEK（16進で64文字）の両方があれば、
	// 投稿の本文・表示名・自己紹介を暗号の列に書く。DATA_KEY_CACHE は鍵をメモリに覚える長さ（0 で覚えない）。
	// 退会で鍵を消した時、ほかの台の覚えはこの長さまで残る（その間は、まだ消えていない行を開けてしまう）
	var keys *datakey.Keyring
	if h := os.Getenv("DATA_KEK"); h != "" && d.keysPool != nil {
		k, err := hex.DecodeString(h)
		if err != nil || len(k) != 32 {
			return nil, errors.New("DATA_KEK は16進で64文字（32バイト）にしてください")
		}
		if keys, err = datakey.New(&keystore.Store{Pool: d.keysPool}, k, durationEnv("DATA_KEY_CACHE", 30*time.Second)); err != nil {
			return nil, err
		}
		// 違う KEK なら起動しない（day90 ステップ4。復元で鍵の控えを取り違えた時に気づくため）。DB に聞けないだけなら、今までどおり起動する
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = keys.Check(ctx)
		cancel()
		if errors.Is(err, datakey.ErrWrongKEK) {
			return nil, err
		} else if err != nil {
			slog.Warn("DATA_KEK を確かめられませんでした", "err", err)
		}
	}
	slog.Info("data keys", "enabled", keys != nil, "ledger", d.ledgerPool != nil)
	// social を先に作る。account の退会の消す係が、social の持ち物を消す口（Erase）を使う（day60 ステップ2）
	soc, err := social.New(social.Deps{Pool: d.socialPool, ReadPool: d.socialRead, ReadAfterWrite: os.Getenv("READ_AFTER_WRITE"), StickyFor: durationEnv("READ_STICKY_FOR", 5*time.Second),
		ReadTimeout: durationEnv("READ_REPLICA_TIMEOUT", 200*time.Millisecond), ReadBreak: durationEnv("READ_REPLICA_BREAK", 5*time.Second), ReadMaxLag: durationEnv("READ_MAX_LAG", time.Second), Env: env, Notify: d.notify, AI: d.ai, Spec: d.spec, Storage: d.storage, Events: d.events,
		Keys: keys,
		// 判定し直す係（day67 ステップ3）。借りる期限は、1件の判定の持ち時間（AI_MODERATION_BUDGET）× 1周の件数より長くする
		Recheck: social.RecheckConfig{Every: durationEnv("RECHECK_EVERY", 30*time.Second), Lease: durationEnv("RECHECK_LEASE", time.Minute),
			Batch: intEnv("RECHECK_BATCH", 10), Max: intEnv("RECHECK_MAX", 5)},
		BreakerFailures: intEnv("AI_BREAKER_FAILURES", 3), BreakerOpen: durationEnv("AI_BREAKER_OPEN", 30*time.Second)})
	if err != nil {
		return nil, err
	}
	acc, err := account.New(account.Deps{
		Pool: d.accountPool, Env: env, Tokens: jwtTokens{d.cfg}, Logins: loginRate{d.logins}, Mails: loginRate{mails},
		// SES の SMTP（day95 ステップ1）。止めた宛先（bounce・苦情）には送らない（day95 ステップ3）
		MailStatus: (&mailfeedback.Store{Pool: d.accountPool}).Reason, // 画面で「届かない」と言う（day95 ステップ4）
		Mail: &mailfeedback.Mailer{Store: &mailfeedback.Store{Pool: d.accountPool}, Next: &smtp.Mailer{
			Addr: cmp.Or(os.Getenv("SMTP_ADDR"), "mailpit:1025"), From: cmp.Or(os.Getenv("MAIL_FROM"), "no-reply@sns.localhost"),
			User: os.Getenv("SMTP_USER"), Pass: os.Getenv("SMTP_PASS")}},
		Pwned: pwned, Google: d.google, AppURL: cmp.Or(os.Getenv("APP_URL"), "http://localhost:8100"), RefreshTTL: d.cfg.refreshTTL, TOTPKey: totpKey, WebAuthn: webauthn,
		// 同時のハッシュ（day57 ステップ6）。既定は CPU の半分（8 コアなら 4）。残りの半分を、ほかの API（タイムラインなど）に残す
		HashConcurrency: intEnv("PASSWORD_HASH_CONCURRENCY", max(1, runtime.GOMAXPROCS(0)/2)), HashWait: durationEnv("PASSWORD_HASH_WAIT", time.Second),
		// 退会（day60 ステップ2）。account と social は互いを import しないので、ここで social の Erase を渡す
		EraseOthers: eraseOthers(soc, keys), EraseEvery: durationEnv("ERASE_EVERY", 10*time.Second),
		Keys: keys, Ledger: d.ledgerPool,
		OAuth: oauthConfig(),
	})
	if err != nil {
		return nil, err
	}
	return &features{account: acc, social: soc}, nil
}

// eraseOthers は、退会の消す係が account の外で消す物（day60 ステップ3）。social の持ち物を消してから、その人の鍵を消す。
// 鍵を後にするのは、social が消し損ねて次の回にやり直す間も、残った行を開ける（消し直す時に、他人宛ての知らせの名前などを辿れる）ため
func eraseOthers(soc *social.Module, keys *datakey.Keyring) func(context.Context, uuid.UUID, string, int) error {
	return func(ctx context.Context, id uuid.UUID, name string, attempt int) error {
		if err := soc.Erase(ctx, id, name, attempt); err != nil {
			return err
		}
		if keys == nil {
			return nil
		}
		return keys.Shred(ctx, id)
	}
}

// oauthConfig は、OAuth の認可サーバーの設定（day68 ステップ2）。OAUTH_SIGNING_KEY がなければ nil（窓口は 404）
func oauthConfig() *account.OAuth {
	key := os.Getenv("OAUTH_SIGNING_KEY")
	if key == "" {
		slog.Info("oauth", "enabled", false)
		return nil
	}
	o := &account.OAuth{Issuer: cmp.Or(os.Getenv("OAUTH_ISSUER"), "http://localhost:8100"), SigningKey: key,
		Resources:  strings.Split(cmp.Or(os.Getenv("OAUTH_RESOURCES"), "http://127.0.0.1:8104"), ","),
		RefreshTTL: durationEnv("OAUTH_REFRESH_TTL", 30*24*time.Hour),
		V2Audience: cmp.Or(os.Getenv("OAUTH_V2_AUDIENCE"), "http://localhost:8101/v2"), Exchangers: exchangers(os.Getenv("OAUTH_EXCHANGE_CLIENTS"))}
	ids := make([]string, 0, len(o.Exchangers))
	for _, e := range o.Exchangers {
		ids = append(ids, e.ID)
	}
	slog.Info("oauth", "enabled", true, "issuer", o.Issuer, "resources", o.Resources,
		"exchangers", ids, "v2Audience", o.V2Audience)
	return o
}

// exchangers は、OAUTH_EXCHANGE_CLIENTS（`ID=秘密@替えてよい宛先`、カンマ区切り）を読む（day68 ステップ3）。
// 例: sns-mcp=<秘密>@http://127.0.0.1:8104。宛先は、そのクライアント自身（MCP サーバー）の URL
func exchangers(v string) []account.Exchanger {
	var out []account.Exchanger
	for _, item := range strings.Split(v, ",") {
		id, rest, ok1 := strings.Cut(strings.TrimSpace(item), "=")
		secret, res, ok2 := strings.Cut(rest, "@")
		if !ok1 || !ok2 || id == "" || len(secret) < 32 || res == "" {
			if item != "" {
				slog.Error("OAUTH_EXCHANGE_CLIENTS の形が違います（ID=32 文字以上の秘密@宛先）。この項目は使いません", "id", id)
			}
			continue
		}
		out = append(out, account.Exchanger{ID: id, Secret: secret, Resources: []string{strings.TrimSuffix(res, "/")}})
	}
	return out
}

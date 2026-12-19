package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"sns-api/internal/account"
	"sns-api/internal/adapter/hibp"
	"sns-api/internal/adapter/nextjs"
	"sns-api/internal/social"
	"sns-api/oapi"

	"github.com/exaring/otelpgx"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/jackc/pgx/v5/pgxpool"
	middleware "github.com/oapi-codegen/nethttp-middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

func main() {
	ctx := context.Background()
	stdout := newStdoutHandler(os.Stdout)
	slog.SetDefault(slog.New(stdout))
	shutdownOTel, otelLogs, err := setupOTel(ctx)
	if err != nil {
		slog.Error("OpenTelemetry の設定に失敗しました", "err", err)
		os.Exit(1)
	}
	defer shutdownOTel(context.Background())
	if otelLogs != nil {
		// 標準出力（trace_id 付きの JSON）と Loki の両方に出す（ステップ4）
		slog.SetDefault(slog.New(slog.NewMultiHandler(stdout, otelLogs)))
	}

	// モジュールごとに別のロールで繋ぐ（day36 ステップ3）。DATABASE_URL_ACCOUNT・DATABASE_URL_SOCIAL がなければ DATABASE_URL（1つのロール）を使う
	accountPool, err := openPool(ctx, "DATABASE_URL_ACCOUNT")
	if err != nil {
		slog.Error("DBの設定が読めません", "err", err)
		os.Exit(1)
	}
	defer accountPool.Close()
	socialPool, err := openPool(ctx, "DATABASE_URL_SOCIAL")
	if err != nil {
		slog.Error("DBの設定が読めません", "err", err)
		os.Exit(1)
	}
	defer socialPool.Close()
	// social の読み取りだけを向ける先（day58 ステップ1）。DATABASE_URL_SOCIAL_READ がなければ nil（socialPool で読む）
	var socialRead *pgxpool.Pool
	if os.Getenv("DATABASE_URL_SOCIAL_READ") != "" {
		if socialRead, err = openPool(ctx, "DATABASE_URL_SOCIAL_READ"); err != nil {
			slog.Error("DBの設定が読めません", "err", err)
			os.Exit(1)
		}
		defer socialRead.Close()
	}

	// 消し終えた人の台帳と、利用者ごとの鍵（day60 ステップ3）。どちらも sns とは別の DB。設定がなければ nil（使わない）
	var ledgerPool, keysPool *pgxpool.Pool
	for _, o := range []struct {
		key string
		p   **pgxpool.Pool
	}{{"DATABASE_URL_LEDGER", &ledgerPool}, {"DATABASE_URL_KEYS", &keysPool}} {
		if os.Getenv(o.key) == "" {
			continue
		}
		if *o.p, err = openPool(ctx, o.key); err != nil {
			slog.Error("DBの設定が読めません", "key", o.key, "err", err)
			os.Exit(1)
		}
		defer (*o.p).Close()
	}

	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		slog.Error("JWT_SECRET を32文字以上で設定してください")
		os.Exit(1)
	}
	cfg := authConfig{
		jwtSecret:  []byte(secret),
		accessTTL:  durationEnv("ACCESS_TTL", 5*time.Minute),
		refreshTTL: durationEnv("REFRESH_TTL", 7*24*time.Hour),
	}
	notify := &nextjs.Notifier{URL: os.Getenv("BFF_REVALIDATE_URL"), Secret: os.Getenv("REVALIDATE_SECRET"), Client: &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)}}
	spec, err := oapi.GetSwagger()
	if err != nil {
		slog.Error("仕様が読めません", "err", err)
		os.Exit(1)
	}
	retries, _ := strconv.Atoi(cmp.Or(os.Getenv("AI_MAX_RETRIES"), "2"))
	aiCfg := social.AIConfig{
		APIKey: os.Getenv("ANTHROPIC_API_KEY"), BaseURL: os.Getenv("AI_BASE_URL"),
		Model: cmp.Or(os.Getenv("AI_MODEL"), "claude-haiku-5-5"), Effort: cmp.Or(os.Getenv("AI_EFFORT"), "low"), Retries: retries,
		Timeout: durationEnv("AI_TIMEOUT", 20*time.Second), ModerationBudget: durationEnv("AI_MODERATION_BUDGET", 4*time.Second),
	}
	// 画像の置き場所（day55）。STORAGE_ENDPOINT が空なら画像は使わない
	storage := social.StorageConfig{
		Config: social.StorageConn{
			Endpoint: os.Getenv("STORAGE_ENDPOINT"), PublicEndpoint: os.Getenv("STORAGE_PUBLIC_ENDPOINT"),
			Region: cmp.Or(os.Getenv("STORAGE_REGION"), "us-east-1"), AccessKey: os.Getenv("STORAGE_ACCESS_KEY"), SecretKey: os.Getenv("STORAGE_SECRET_KEY"),
			Incoming: cmp.Or(os.Getenv("STORAGE_INCOMING_BUCKET"), "sns-incoming"), Media: cmp.Or(os.Getenv("STORAGE_MEDIA_BUCKET"), "sns-media"), AppOrigin: cmp.Or(os.Getenv("APP_URL"), "http://localhost:8100"),
		},
		MaxSize: int64(floatEnv("UPLOAD_MAX_BYTES", 10<<20)), TTL: durationEnv("UPLOAD_TTL", 10*time.Minute),
		MaxPixels: int64(floatEnv("UPLOAD_MAX_PIXELS", 40e6)), Setup: os.Getenv("STORAGE_SETUP") == "1",
		// 投稿に付けなかった画像を残す長さと、消しに回る間隔（ステップ5）
		UnusedAfter: durationEnv("UPLOAD_UNUSED_AFTER", 24*time.Hour), SweepEvery: durationEnv("UPLOAD_SWEEP_EVERY", time.Hour),
		// 読む URL（ステップ6）。1時間の区切りで同じ URL にし、期限は区切り + BFF の作り置きの最長（web/src/lib/public.ts の expire 3600 秒）
		URLWindow: durationEnv("MEDIA_URL_WINDOW", time.Hour), URLTTL: durationEnv("MEDIA_URL_TTL", 2*time.Hour),
	}
	slog.Info("storage", "enabled", storage.Endpoint != "", "maxPixels", storage.MaxPixels)
	// Google でのログイン（day29）。Go が持つのはクライアント ID（aud を確かめる）だけで、秘密の値は BFF が持つ
	var gv *account.Google
	if id := os.Getenv("GOOGLE_CLIENT_ID"); id != "" {
		gv = &account.Google{Issuer: cmp.Or(os.Getenv("OIDC_ISSUER"), "https://accounts.google.com"), ClientID: id, HTTP: &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)}}
	}
	slog.Info("google", "enabled", gv != nil)
	// ログインの試行（day31 ステップ2）。IP ごとに続けて LOGIN_IP_BURST 回、その後は LOGIN_IP_EVERY に1回。名前ごとも同じ形
	// 回数のバケツの置き場所（day34 ステップ3）。RATE_REDIS_URL があれば Redis（台が何台でも上限は1つ）、空なら各台のメモリ。
	// Redis に聞けない時の振る舞いは RATE_FAIL（open = 数えずに通す、closed = 断る）
	rs, err := newRedisBuckets(os.Getenv("RATE_REDIS_URL"), durationEnv("RATE_REDIS_TIMEOUT", 200*time.Millisecond), durationEnv("RATE_REDIS_BREAK", 5*time.Second))
	if err != nil {
		slog.Error("RATE_REDIS_URL が読めません", "err", err)
		os.Exit(1)
	}
	fail, err := parseFailMode(os.Getenv("RATE_FAIL"))
	if err != nil {
		slog.Error("設定が読めません", "err", err)
		os.Exit(1)
	}
	slog.Info("rate buckets", "redis", rs != nil, "onRedisDown", string(fail))
	logins := newLoginLimiter("login", durationEnv("LOGIN_IP_EVERY", 10*time.Second), int(floatEnv("LOGIN_IP_BURST", 20)),
		durationEnv("LOGIN_NAME_EVERY", time.Minute), int(floatEnv("LOGIN_NAME_BURST", 10)), rs, fail)
	// 漏えい済みのパスワード（day31 ステップ3）
	var pwned *hibp.Checker
	if u := cmp.Or(os.Getenv("PWNED_PASSWORDS_URL"), "https://api.pwnedpasswords.com"); u != "off" {
		pwned = &hibp.Checker{Base: u, Client: &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)}}
	}
	slog.Info("pwned passwords", "enabled", pwned != nil)
	// 知らせを台をまたいで配る Redis（day56 ステップ4）。空ならこの台の接続にだけ配る
	noticeRedis, err := newNoticeRedis(os.Getenv("NOTICE_REDIS_URL"), durationEnv("NOTICE_REDIS_TIMEOUT", 200*time.Millisecond))
	if err != nil {
		slog.Error("NOTICE_REDIS_URL が読めません", "err", err)
		os.Exit(1)
	}
	slog.Info("notices", "redis", noticeRedis != nil)
	// socialPool は day74 の片付けで渡し忘れ、起動の直後に nil のプールで落ちていた。go test は通り、API を起こして叩いて見つかった（day75 ステップ4）
	f, err := newFeatures(deps{accountPool: accountPool, socialPool: socialPool, socialRead: socialRead, ledgerPool: ledgerPool, keysPool: keysPool, cfg: cfg, notify: notify, pwned: pwned, google: gv, ai: aiCfg, storage: storage, spec: spec, rs: rs, fail: fail, logins: logins,
		// 知らせ（day56 ステップ2）。黙っている接続を中継に切られないよう、SSE_PING ごとに注釈を送る（0 で送らない）
		events: social.EventsConfig{Ping: durationEnv("SSE_PING", 25*time.Second), Redis: noticeRedis}})
	if err != nil {
		slog.Error("機能の組み立てに失敗しました", "err", err)
		os.Exit(1)
	}
	slog.Info("ai", "enabled", f.social.AIEnabled)
	startMailFeedback(ctx, accountPool) // SES の bounce と苦情（day95 ステップ3）
	// トークンの世代を覚える長さ（day64 ステップ4）。TTL の間は DB を引かない、STALE は DB に聞けない時に読み取りだけ覚えで通す長さ。どちらも 0 で今までどおり
	gens := newGenCache(durationEnv("TOKEN_GEN_TTL", 0), durationEnv("TOKEN_GEN_STALE", 0))
	slog.Info("token generation cache", "enabled", gens != nil)
	handler, err := newHandler(&server{store: &store{acc: f.account, gens: gens}, cfg: cfg, rs: rs, fail: fail, flags: newFlags(), accountModule: f.account, socialModule: f.social})
	if err != nil {
		slog.Error("起動に失敗しました", "err", err)
		os.Exit(1)
	}
	startPprof() // 実験用（day57 ステップ3）。LAB_PPROF=1 の時だけ :6060
	slog.Info("bff auth", "mode", os.Getenv("BFF_AUTH"))
	if os.Getenv("BFF_AUTH") == "mtls" { // BFF が証明書で話す TLS の口（day76 ステップ5）
		if err := startMTLS(handler); err != nil {
			slog.Error("mTLS の口を開けません", "err", err)
			os.Exit(1)
		}
	}
	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	// SIGTERM で処理中を終えてから戻る（day59 ステップ2）。戻ると defer で pool を閉じ、OpenTelemetry の溜めた分を送り切る
	if err := serve(addr, handler, f.social.CloseStreams); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("サーバーが止まりました", "err", err)
		os.Exit(1)
	}
}

// openPool は、環境変数 key の接続先（なければ DATABASE_URL）で繋ぐ。SQL ごとにスパンを作る（リクエストのスパンの子になる）。パラメーター（$1 の値）は既定では記録されない
func openPool(ctx context.Context, key string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(cmp.Or(os.Getenv(key), os.Getenv("DATABASE_URL")))
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()
	return pgxpool.NewWithConfig(ctx, cfg)
}

// uuidPattern は RFC 9562 の UUID（版の桁 1〜8、Nil・Max も含める。day23 と同じ）
const uuidPattern = `^(?:[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`

func dateEnv(key, def string) time.Time {
	t, err := time.Parse(time.DateOnly, cmp.Or(os.Getenv(key), def))
	if err != nil {
		t, _ = time.Parse(time.DateOnly, def)
	}
	return t
}

func floatEnv(key string, def float64) float64 {
	if f, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil && f > 0 {
		return f
	}
	return def
}

func intEnv(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n > 0 {
		return n
	}
	return def
}

func durationEnv(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return d
	}
	return def
}

// newHandler は、外側から順に OTel のスパン（ステップ1）→ identify（誰かを調べる）→ 検証（仕様の security で止める）→ 生成したルーティング、と重ねる（day23 と同じ）。
// 入口は2つ（day27 ステップ2）。どちらも同じハンドラー（mux）に届き、違うのは「どの仕様で検証するか」と「どの印を受けるか」だけ
//
//	/     … 内部（BFF が JWT で呼ぶ）。仕様は openapi.yaml。API キーは断る
//	/v1/  … 外向け（アカウントを持つ人が API キーで呼ぶ）。仕様は x-public の操作だけの v1.yaml。それ以外のパスは 404
func newHandler(s *server) (http.Handler, error) {
	openapi3.DefineStringFormatValidator("uuid", openapi3.NewRegexpFormatValidator(uuidPattern))
	spec, err := oapi.GetSwagger()
	if err != nil {
		return nil, err
	}
	v1, err := openapi3.NewLoader().LoadFromData(oapi.V1Spec)
	if err != nil {
		return nil, err
	}
	v2, err := openapi3.NewLoader().LoadFromData(oapi.V2Spec)
	if err != nil {
		return nil, err
	}
	v1.Servers, v2.Servers = nil, nil // servers の /v1・/v2 を、検証のルーティングに含めない（StripPrefix で外してから来る）

	strict := oapi.NewStrictHandlerWithOptions(s, nil, oapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error(), nil)
		},
		// ハンドラーがエラーを返した時。中身は外に出さず、ログにだけ残す
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, account.ErrHashBusy) { // パスワードのハッシュの席が埋まっている（day57 ステップ6）。早めに断り、1 秒後にやり直してもらう
				slog.WarnContext(r.Context(), "password hashing busy", "method", r.Method, "path", r.URL.Path)
				w.Header().Set("Retry-After", "1")
				writeProblem(w, http.StatusServiceUnavailable, "混み合っています。少し待ってからやり直してください", nil)
				return
			}
			if errors.Is(err, errRateStore) {
				slog.WarnContext(r.Context(), "rate store unavailable", "method", r.Method, "path", r.URL.Path)
				writeRateStoreDown(w)
				return
			}
			slog.ErrorContext(r.Context(), "handler error", "method", r.Method, "path", r.URL.Path, "err", err)
			writeProblem(w, http.StatusInternalServerError, "", nil)
		},
	})

	mux := http.NewServeMux()
	oapi.HandlerWithOptions(strict, oapi.StdHTTPServerOptions{
		BaseRouter:  mux,
		Middlewares: []oapi.MiddlewareFunc{withRoute},
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error(), nil)
		},
	})

	// 回数の制限は外向けだけ（ステップ3）。内部の口は BFF だけが呼び、BFF の1つの印で全員の分が来るので、キーごとには数えられない。
	// v1 と v2 で同じバケツを使う（版を替えれば2倍呼べる、にしない）
	limiter := newKeyLimiter(floatEnv("V1_RATE_PER_SEC", 5), int(floatEnv("V1_BURST", 20)), s.rs, s.fail)
	check := os.Getenv("CHECK_RESPONSES") == "1"
	end := &sunset{
		deprecated: dateEnv("V1_DEPRECATED_AT", "2026-10-20"),
		sunset:     dateEnv("V1_SUNSET_AT", "2027-04-20"),
		successor:  "/v2",
		docs:       cmp.Or(os.Getenv("V1_SUNSET_DOCS"), "http://localhost:8101/docs/v1-to-v2"),
	}
	v1h, err := version(v1, v2Changes, end, check, mux)
	if err != nil {
		return nil, err
	}
	v2h, err := version(v2, nil, nil, check, mux)
	if err != nil {
		return nil, err
	}
	external := func(prefix string, spec *openapi3.T, h http.Handler) http.Handler {
		return noStore(http.StripPrefix(prefix, withSurface(prefix, identify(s.cfg, s.store, true, limiter.middleware(validator(spec, h))))))
	}
	root := http.NewServeMux()
	// 内部の口は、BFF の証明を求める（day76 ステップ5。BFF_AUTH が空なら何もしない）
	bff := requireBFF(os.Getenv("BFF_AUTH"), []byte(os.Getenv("SERVICE_TOKEN_KEY")), withClientIP(os.Getenv("PROXY_SECRET"), identify(s.cfg, s.store, false, validator(spec, mux))))
	root.Handle("/", withInstance(labFaults(bff)))
	root.Handle("/v1/", external("/v1", v1, v1h))
	root.Handle("/v2/", external("/v2", v2, v2h))
	docsHandler(root) // 外向けのドキュメントと仕様（印なし。ステップ5）
	// OAuth の外の窓口（day68 ステップ2）。仕様の検証・identify を通さない（JWT も API キーも付かない。RFC の形で答える）
	s.accountModule.OAuthRoutes(root)
	return withOTel(limitBody(root)), nil
}

// noStore は、外向けの応答をどこにも保存させない（day88 ステップ3）。外向けは Bearer で呼ばれ、中身は持ち主ごと。
// Cache-Control がないと、iOS の URLSession（RN の fetch も同じ）は既定の URLCache に、Authorization 付きの要求と応答を
// アプリの Library/Caches/<bundle id>/Cache.db にそのまま書いた（day88 ステップ2）。共有のキャッシュは Authorization 付きを保存しないが、
// 端末の中の private なキャッシュは保存してよい（RFC 9111 3.5）ので、サーバーが no-store で断る
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// validator は、仕様に合わないリクエストを止める。仕様にない操作は 404 なので、v1.yaml で検証すると、内部の操作には届かない
func validator(spec *openapi3.T, next http.Handler) authed {
	spec.Servers = nil // servers の /v1 などのパスを、検証のルーティングに含めない（StripPrefix で外してから来る）
	return authed{middleware.OapiRequestValidatorWithOptions(spec, &middleware.Options{
		Options: openapi3filter.Options{
			MultiError:         true,
			AuthenticationFunc: authenticate,
		},
		ErrorHandlerWithOpts: validationErrorHandler,
	})(next)}
}

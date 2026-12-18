package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sns-api/internal/account"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// store は、認証のミドルウェアが「誰か」を調べるための入れ物（世代の確認・API キーから持ち主を引く）。表は account のモジュールが持ち、ここは口を呼ぶだけ（day36）
type store struct {
	acc  *account.Module
	gens *genCache // トークンの世代の覚え（day64 ステップ4）。nil なら毎回 DB
}

// authConfig は認証の設定。値は環境変数から（main.go）
type authConfig struct {
	jwtSecret  []byte        // JWT の署名の鍵（HS256）
	accessTTL  time.Duration // アクセストークンの期限
	refreshTTL time.Duration // リフレッシュトークンの期限
}

const (
	jwtIssuer   = "sns"
	jwtAudience = "sns"
	bcryptCost  = 10
)

// ---- リクエストに付ける「誰か」 ----

// principal は、リクエストを送った人。day23 と違い、Cookie のセッションはこの API にない（BFF が持つ）。
// API キーで来た時は、キーの持ち主として扱い、キーの範囲（scopes）を持つ（day27 ステップ1）
type principal struct {
	id     uuid.UUID
	name   string
	viaKey bool      // API キーで来たか（false なら JWT）
	keyID  uuid.UUID // API キーの id（回数の制限で数える単位。ステップ3）
	scopes []string  // API キーの範囲。JWT の時は空
	// OAuth のトークン（交換したもの、aud=/v2）で来た時（day68 ステップ3）。viaKey も true にし、範囲・回数の制限を API キーと同じ道で効かせる
	viaOAuth           bool
	oauthClient, actor string
	gen                int       // JWT の世代（day32 ステップ4。DB の token_generation と比べる）
	exp                time.Time // JWT の期限（day56 ステップ2。開いたままの接続をここで閉じる）。API キーの時は空
}

type ctxKey int

const (
	principalKey ctxKey = iota
)

// surfaceKey は、どの入口から来たか（"" = 内部、"/v1" = 外向け）。スパンの名前に付ける
const surfaceKey ctxKey = principalKey + 1

func withSurface(prefix string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), surfaceKey, prefix)))
	})
}

func surfaceFrom(ctx context.Context) string {
	s, _ := ctx.Value(surfaceKey).(string)
	return s
}

func principalFrom(ctx context.Context) (principal, bool) {
	p, ok := ctx.Value(principalKey).(principal)
	return p, ok
}

// viewerID は、ログインしていれば自分の id、していなければ nil（SQL に NULL として渡す）
func viewerID(ctx context.Context) *uuid.UUID {
	if p, ok := principalFrom(ctx); ok {
		return &p.id
	}
	return nil
}

// authed は、identify の内側にだけ置けるハンドラー（day89 ステップ6）。「誰か」を ctx から読む関所（回数の制限・仕様の検証）がこれを返し、
// 受け取れるのは identify だけなので、順番を間違えるとビルドが落ちる。http.Handler は満たさない（満たすと、identify なしで使えてしまう）
type authed struct{ h http.Handler }

// identify は、Authorization ヘッダーから「誰か」を調べて、リクエストに付ける。
// `sns_` で始まれば API キー（DB を引く）、それ以外は JWT（署名を確かめるだけ）として読む（day27 ステップ1）。
// 付いていなければ止めない（止めるのは検証のミドルウェアの authenticate）。付いていて正しくなければ、ここで 401 にする。
// 仕様の security に {}（なくてもよい）がある操作では、kin-openapi が {} の側で通すので、期限切れのトークンでも
// 「ログインしていない人」として 200 が返り、BFF は更新すべきだと気づけなかった（ステップ1）
// 入口ごとに受ける印を1つにする（day27 ステップ2）。keyEntry が true の入口（/v1）は API キーだけ、false（内部）は JWT だけ。
// 外の利用者に版の付かない内部の口を使わせず、BFF の JWT を外向けの口（回数の制限などの決まりが違う）に流さない
func identify(cfg authConfig, st *store, keyEntry bool, next authed) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if h := r.Header.Get("Authorization"); h != "" {
			raw, _ := strings.CutPrefix(h, "Bearer ")
			var p principal
			var err error
			isKey := strings.HasPrefix(raw, account.APIKeyPrefix)
			// /v2 は、API キーに加えて、OAuth のトークン（MCP サーバーが交換で受け取った aud=/v2 のもの）も受ける（day68 ステップ3）。
			// /v1 は凍結したので受けない（受ける印を増やさない）
			if keyEntry && surfaceFrom(ctx) == "/v2" && account.IsOAuthToken(raw) {
				isKey = true
			}
			switch {
			case isKey != keyEntry:
				err = errWrongEntry
			case isKey && account.IsOAuthToken(raw):
				p, err = st.oauthPrincipal(ctx, raw)
			case isKey:
				p, err = st.apiKeyPrincipal(ctx, raw)
			default:
				p, err = parseAccessToken(cfg, raw)
				if err == nil {
					err = st.checkNotRevoked(ctx, p, r.Method == http.MethodGet || r.Method == http.MethodHead)
				}
			}
			if errors.Is(err, errWrongEntry) {
				detail := "API キーは /v1 の API で使ってください"
				if keyEntry {
					detail = "/v1 の API は API キーで呼んでください"
				}
				w.Header().Set("WWW-Authenticate", `Bearer realm="sns", error="invalid_token"`)
				writeProblem(w, http.StatusUnauthorized, detail, nil)
				return
			}
			if errors.Is(err, errKeyInvalid) || errors.Is(err, errTokenInvalid) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="sns", error="invalid_token"`)
				writeProblem(w, http.StatusUnauthorized, err.Error(), nil)
				return
			}
			if err != nil {
				slog.ErrorContext(ctx, "identify", "err", err)
				writeProblem(w, http.StatusInternalServerError, "", nil)
				return
			}
			ctx = context.WithValue(ctx, principalKey, p)
		}
		// この台で世代を進めたら、覚えを捨てる（day64 ステップ4）。ほかの台は ttl が過ぎるまで古い覚えのまま
		if st.gens != nil && bumpsGeneration(r.Method, r.URL.Path) {
			rec := &statusRecorder{ResponseWriter: w}
			next.h.ServeHTTP(rec, r.WithContext(ctx))
			if rec.status >= 200 && rec.status < 300 {
				st.gens.clear()
			}
			return
		}
		next.h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// authenticate は、検証のミドルウェア（kin-openapi）が、操作の security に書いた方式ごとに呼ぶ（どれか1つが通れば通す）。
// 正しくないトークンは identify で止めたので、ここに来るのは「付いていない」か「正しい」かだけ。
// API キーは、仕様に書いた範囲（apiKey: [write] など）を全部持っている時だけ通す（day27 ステップ1）
func authenticate(_ context.Context, in *openapi3filter.AuthenticationInput) error {
	p, ok := principalFrom(in.RequestValidationInput.Request.Context())
	if !ok {
		return errors.New("ログインしていません")
	}
	switch in.SecuritySchemeName {
	case "bearerJWT":
		if !p.viaKey {
			return nil
		}
		return errors.New("この操作は API キーでは使えません")
	case "apiKey":
		if !p.viaKey {
			return errors.New("API キーではありません")
		}
		for _, need := range in.Scopes {
			if !slices.Contains(p.scopes, need) {
				return &scopeError{need: in.Scopes}
			}
		}
		return nil
	}
	return fmt.Errorf("知らない方式です: %s", in.SecuritySchemeName)
}

// scopeError は、API キーの範囲が足りない時。検証のエラーの扱い（problem.go）で 403 にする（401 だと、キーを替えれば通ると読める）
type scopeError struct{ need []string }

func (e *scopeError) Error() string {
	return "API キーの範囲が足りません（要る範囲: " + strings.Join(e.need, ", ") + "）"
}

// ---- JWT ----

var errTokenInvalid = errors.New("アクセストークンが正しくありません")

// accessClaims は、id（sub）と名前と世代だけ。day23 のステップ3で、役割を入れると外しても期限まで残ったので、権限に関わる値は入れない。
// 世代（gen）は、止めた時に DB の世代と比べる（day32 ステップ4）
type accessClaims struct {
	Name string `json:"name"`
	Gen  int    `json:"gen"`
	jwt.RegisteredClaims
}

func issueAccessToken(cfg authConfig, id uuid.UUID, name string, gen int) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Name: name,
		Gen:  gen,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   id.String(),
			Issuer:    jwtIssuer,
			Audience:  jwt.ClaimStrings{jwtAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(cfg.accessTTL)),
		},
	}).SignedString(cfg.jwtSecret)
}

func parseAccessToken(cfg authConfig, raw string) (principal, error) {
	var c accessClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return cfg.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithAudience(jwtAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return principal{}, fmt.Errorf("%w: %w", errTokenInvalid, err)
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return principal{}, errTokenInvalid
	}
	return principal{id: id, name: c.Name, gen: c.Gen, exp: c.ExpiresAt.Time}, nil
}

// checkNotRevoked は、トークンの世代が DB の世代と違えば断る（day32 ステップ4）。リセットなどで世代を進めると、前のトークンは次のリクエストから断られる。
// 署名を確かめるだけなら DB を引かずに済むのが JWT の良さだったが、それだと止めても期限（5分）まで使えた（day31 で約 276 秒）。
// ここで毎リクエスト1回 DB を引く。消された利用者のトークンも、ここで断る。
// 時刻で比べる形（tokens_valid_after）を先に試すと、iat が秒の単位のため、リセットと同じ秒にログインし直したトークンも断られた
// day64 ステップ4 から、TOKEN_GEN_TTL の間は台のメモリに覚えた世代で判定し、DB に聞けない時は読み取りだけ TOKEN_GEN_STALE の間は覚えで通す（gencache.go）
func (s *store) checkNotRevoked(ctx context.Context, p principal, readOnly bool) error {
	return checkGeneration(ctx, s.gens, s.acc.TokenGeneration, p, readOnly)
}

// checkGeneration は checkNotRevoked の中身。世代を引く口を差し替えてテストする（day64 ステップ4）
func checkGeneration(ctx context.Context, gens *genCache, lookup func(context.Context, uuid.UUID) (int, error), p principal, readOnly bool) error {
	// 覚えた世代が新しければ DB を引かない（day64 ステップ4。TOKEN_GEN_TTL）
	if gen, ok := gens.fresh(p.id); ok {
		return compareGen(p, gen)
	}
	gen, err := lookup(ctx, p.id)
	if errors.Is(err, account.ErrUserGone) {
		gens.forget(p.id)
		return errTokenInvalid
	}
	if err != nil {
		// DB に聞けない時、読み取りだけは最後に知っていた世代で通す（day64 ステップ4。TOKEN_GEN_STALE）。書き込みは今までどおり 500
		if g, age, ok := gens.fallback(p.id); ok && readOnly {
			slog.WarnContext(ctx, "トークンの世代: DB に聞けないので覚えで判定します", "user", p.id, "age", age.Round(time.Millisecond).String(), "err", err)
			return compareGen(p, g)
		}
		return err
	}
	gens.put(p.id, gen)
	return compareGen(p, gen)
}

func compareGen(p principal, gen int) error {
	if p.gen != gen {
		return fmt.Errorf("%w: 止められたトークンです", errTokenInvalid)
	}
	return nil
}

// ---- 端末の印（day31 ステップ2） ----

// 名前ごとの試行の上限は、他人が名前を知っていれば、わざと間違えて本人を締め出せる。前にその端末で成功した印があれば、名前ごとの上限で止めない。
// 印は「この名前で、この端末が成功した」だけを言う JWT。aud を分けて、アクセストークン（aud = sns）として使えないようにする
const (
	deviceAudience = "sns-device"
	deviceTTL      = 90 * 24 * time.Hour
)

func issueDeviceToken(cfg authConfig, name string) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   name,
		Issuer:    jwtIssuer,
		Audience:  jwt.ClaimStrings{deviceAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(deviceTTL)),
	}).SignedString(cfg.jwtSecret)
}

// trustedDevice は、印が正しく、その名前のものか
func trustedDevice(cfg authConfig, raw *string, name string) bool {
	if raw == nil {
		return false
	}
	var c jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(*raw, &c, func(*jwt.Token) (any, error) { return cfg.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithAudience(deviceAudience),
		jwt.WithExpirationRequired(),
	)
	return err == nil && c.Subject == name
}

// ---- 2 段目の切符（day38） ----

// パスワードが通ったことだけを言う JWT。2 段階認証を有効にした人は、パスワードの後にこれを受け取り、コードと一緒に返して初めてトークンを受け取る。
// aud を分けて、アクセストークン・端末の印として使えないようにする。期限は短く、持ち主は sub の利用者 ID と名前
const (
	ticketAudience = "sns-mfa"
	ticketTTL      = 5 * time.Minute
)

func issueTicket(cfg authConfig, id uuid.UUID, name string) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Name: name,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   id.String(),
			Issuer:    jwtIssuer,
			Audience:  jwt.ClaimStrings{ticketAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ticketTTL)),
		},
	}).SignedString(cfg.jwtSecret)
}

func parseTicket(cfg authConfig, raw string) (id uuid.UUID, name string, ok bool) {
	var c accessClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return cfg.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithAudience(ticketAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return uuid.Nil, "", false
	}
	id, err = uuid.Parse(c.Subject)
	return id, c.Name, err == nil
}

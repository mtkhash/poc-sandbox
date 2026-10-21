package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"sns-api/oapi"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/text/unicode/norm"
)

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
	gen    int       // JWT の世代（day32 ステップ4。DB の token_generation と比べる）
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

// identify は、Authorization ヘッダーから「誰か」を調べて、リクエストに付ける。
// `sns_` で始まれば API キー（DB を引く）、それ以外は JWT（署名を確かめるだけ）として読む（day27 ステップ1）。
// 付いていなければ止めない（止めるのは検証のミドルウェアの authenticate）。付いていて正しくなければ、ここで 401 にする。
// 仕様の security に {}（なくてもよい）がある操作では、kin-openapi が {} の側で通すので、期限切れのトークンでも
// 「ログインしていない人」として 200 が返り、BFF は更新すべきだと気づけなかった（ステップ1）
// 入口ごとに受ける印を1つにする（day27 ステップ2）。keyEntry が true の入口（/v1）は API キーだけ、false（内部）は JWT だけ。
// 外の利用者に版の付かない内部の口を使わせず、BFF の JWT を外向けの口（回数の制限などの決まりが違う）に流さない
func identify(cfg authConfig, st *store, keyEntry bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if h := r.Header.Get("Authorization"); h != "" {
			raw, _ := strings.CutPrefix(h, "Bearer ")
			var p principal
			var err error
			isKey := strings.HasPrefix(raw, apiKeyPrefix)
			switch {
			case isKey != keyEntry:
				err = errWrongEntry
			case isKey:
				p, err = st.apiKeyPrincipal(ctx, hashToken(raw))
			default:
				p, err = parseAccessToken(cfg, raw)
				if err == nil {
					err = st.checkNotRevoked(ctx, p)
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
		next.ServeHTTP(w, r.WithContext(ctx))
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

// ---- パスワード（day23 と同じ） ----

// dummyHash は、いない名前でも bcrypt を1回まわすためのハッシュ（まわさないと、登録された名前が時間で分かる。day23 のステップ1）
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcryptCost)

// normalizePassword は、Unicode の NFC にそろえる（day31 ステップ3。NIST SP 800-63B-4）。
// 「が」を1文字（U+304C）で打つ端末と、「か」＋濁点（U+304B U+3099）で打つ端末があり、見た目が同じでもバイトが違うと bcrypt は別物として扱う
func normalizePassword(pw string) string { return norm.NFC.String(pw) }

func hashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(normalizePassword(pw)), bcryptCost) // 72バイトを超えると bcrypt.ErrPasswordTooLong
	return string(h), err
}

func checkPassword(ctx context.Context, st *store, name, pw string) (oapi.Me, bool, error) {
	u, hash, err := st.userByName(ctx, name)
	if errors.Is(err, errNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return oapi.Me{}, false, nil
	}
	if err != nil {
		return oapi.Me{}, false, err
	}
	if hash == "" { // Google だけで登録した人（day29）。パスワードがないので、いない名前と同じに扱う
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return oapi.Me{}, false, nil
	}
	return u, bcrypt.CompareHashAndPassword([]byte(hash), []byte(normalizePassword(pw))) == nil, nil
}

// ---- リフレッシュトークン ----

// newToken は 32バイトのランダムな値。DB には SHA-256 だけを置く
func newToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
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

func issueAccessToken(cfg authConfig, u oapi.Me, gen int) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Name: u.Name,
		Gen:  gen,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.Id.String(),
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
	return principal{id: id, name: c.Name, gen: c.Gen}, nil
}

// checkNotRevoked は、トークンの世代が DB の世代と違えば断る（day32 ステップ4）。リセットなどで世代を進めると、前のトークンは次のリクエストから断られる。
// 署名を確かめるだけなら DB を引かずに済むのが JWT の良さだったが、それだと止めても期限（5分）まで使えた（day31 で約 276 秒）。
// ここで毎リクエスト1回 DB を引く。消された利用者のトークンも、ここで断る。
// 時刻で比べる形（tokens_valid_after）を先に試すと、iat が秒の単位のため、リセットと同じ秒にログインし直したトークンも断られた
func (s *store) checkNotRevoked(ctx context.Context, p principal) error {
	gen, err := s.tokenGeneration(ctx, p.id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errTokenInvalid
	}
	if err != nil {
		return err
	}
	if p.gen != gen {
		return fmt.Errorf("%w: 止められたトークンです", errTokenInvalid)
	}
	return nil
}

func (s *store) tokenGeneration(ctx context.Context, userID uuid.UUID) (int, error) {
	var gen int
	err := s.pool.QueryRow(ctx, `SELECT token_generation FROM users WHERE id = $1`, userID).Scan(&gen)
	return gen, err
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

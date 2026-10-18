package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"sns-api/oapi"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// authConfig は認証の設定。値は環境変数から（main.go）
type authConfig struct {
	jwtSecret  []byte        // JWT の署名の鍵（HS256）
	accessTTL  time.Duration // アクセストークンの期限
	refreshTTL time.Duration // リフレッシュトークンの期限
}

const (
	jwtIssuer   = "day25-sns"
	jwtAudience = "day25-sns"
	bcryptCost  = 10
)

// ---- リクエストに付ける「誰か」 ----

// principal は、リクエストを送った人。day23 と違い、Cookie のセッションはこの API にない（BFF が持つ）
type principal struct {
	id   uuid.UUID
	name string
}

type ctxKey int

const (
	principalKey ctxKey = iota
)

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
// 付いていなければ止めない（止めるのは検証のミドルウェアの authenticate）。付いていて正しくなければ、ここで 401 にする。
// 仕様の security に {}（なくてもよい）がある操作では、kin-openapi が {} の側で通すので、期限切れのトークンでも
// 「ログインしていない人」として 200 が返り、BFF は更新すべきだと気づけなかった（ステップ1）
func identify(cfg authConfig, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if h := r.Header.Get("Authorization"); h != "" {
			raw, _ := strings.CutPrefix(h, "Bearer ")
			p, err := parseAccessToken(cfg, raw)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer realm="day25-sns", error="invalid_token"`)
				writeProblem(w, http.StatusUnauthorized, err.Error(), nil)
				return
			}
			ctx = context.WithValue(ctx, principalKey, p)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// authenticate は、検証のミドルウェア（kin-openapi）が、操作の security に書いた方式ごとに呼ぶ。
// 正しくないトークンは identify で止めたので、ここに来るのは「付いていない」か「正しい」かだけ
func authenticate(_ context.Context, in *openapi3filter.AuthenticationInput) error {
	if _, ok := principalFrom(in.RequestValidationInput.Request.Context()); ok && in.SecuritySchemeName == "bearerJWT" {
		return nil
	}
	return errors.New("ログインしていません")
}

// ---- パスワード（day23 と同じ） ----

// dummyHash は、いない名前でも bcrypt を1回まわすためのハッシュ（まわさないと、登録された名前が時間で分かる。day23 のステップ1）
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcryptCost)

func hashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost) // 72バイトを超えると bcrypt.ErrPasswordTooLong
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
	return u, bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil, nil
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

// accessClaims は、id（sub）と名前だけ。day23 のステップ3で、役割を入れると外しても期限まで残ったので、権限に関わる値は入れない
type accessClaims struct {
	Name string `json:"name"`
	jwt.RegisteredClaims
}

func issueAccessToken(cfg authConfig, u oapi.Me) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Name: u.Name,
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
		return principal{}, fmt.Errorf("アクセストークンが正しくありません: %w", err)
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return principal{}, errors.New("アクセストークンが正しくありません")
	}
	return principal{id: id, name: c.Name}, nil
}

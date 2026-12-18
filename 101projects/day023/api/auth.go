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
	"net/url"
	"strings"
	"time"

	"board-api/oapi"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// authConfig は認証の設定。値は環境変数から（main.go）
type authConfig struct {
	jwtSecret    []byte        // JWT の署名の鍵（HS256）
	accessTTL    time.Duration // アクセストークンの期限
	refreshTTL   time.Duration // リフレッシュトークンの期限
	sessionTTL   time.Duration // セッションの期限
	cookieSecure bool          // Cookie に Secure を付けるか（手元の http://localhost でも、ブラウザは Secure の Cookie を受け取る）
}

const (
	sessionCookie = "sid"
	jwtIssuer     = "day23-board"
	jwtAudience   = "day23-board"
	bcryptCost    = 10 // day16 の PHP・day21 の pgcrypto・day22 の bcryptjs と同じ
)

// ---- リクエストに付ける「誰か」 ----

// principal は、リクエストを送った人。via はどの方式でログインしているか
type principal struct {
	id   uuid.UUID
	name string
	role string
	via  string // "session" か "jwt"
}

func (p principal) isAdmin() bool { return p.role == string(oapi.Admin) }

type ctxKey int

const (
	principalKey ctxKey = iota
	authErrKey
	sessionHashKey
	githubCookieKey
)

func principalFrom(ctx context.Context) (principal, bool) {
	p, ok := ctx.Value(principalKey).(principal)
	return p, ok
}

// identify は、Cookie か Authorization ヘッダーから「誰か」を調べて、リクエストに付けるだけのミドルウェア。
// ここでは止めない（読み取りは誰でもできる）。止めるのは、仕様の security を見る検証のミドルウェア（authenticate）
func identify(st *store, cfg authConfig, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if c, err := r.Cookie(sessionCookie); err == nil {
			// CSRF: Cookie はブラウザが勝手に付けるので、別のサイトのページから送られた書き込みでは使わない。
			// SameSite=Lax で別のサイトからの POST には付かないが、古いブラウザや「同じサイトの別のオリジン」に備えて Origin も見る
			if !safeMethod(r.Method) && !sameOrigin(r) {
				writeProblem(w, http.StatusForbidden, "別のサイトからの書き込みは受け付けません", nil)
				return
			}
			h := hashToken(c.Value)
			u, err := st.sessionUser(ctx, h)
			switch {
			case err == nil:
				ctx = context.WithValue(ctx, principalKey, principal{id: u.Id, name: u.Name, role: string(u.Role), via: "session"})
				ctx = context.WithValue(ctx, sessionHashKey, h)
			case errors.Is(err, errNotFound):
				ctx = context.WithValue(ctx, authErrKey, errors.New("セッションがないか、期限が切れています"))
			default:
				slog.ErrorContext(ctx, "session lookup", "err", err)
				writeProblem(w, http.StatusInternalServerError, "", nil)
				return
			}
		}
		if c, err := r.Cookie(githubCookie); err == nil {
			ctx = context.WithValue(ctx, githubCookieKey, c.Value) // GitHub から戻った時に state を比べる（auth_github.go）
		}
		if raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			if p, err := parseAccessToken(cfg, raw); err == nil {
				ctx = context.WithValue(ctx, principalKey, p)
			} else {
				ctx = context.WithValue(ctx, authErrKey, err)
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func safeMethod(m string) bool { return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions }

// sameOrigin は、Origin がない（curl・サーバーから）か、Host と同じなら true（day22 の route.ts と同じ）
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}

// authenticate は、検証のミドルウェア（kin-openapi）が、操作の security に書いた方式ごとに呼ぶ。
// どれか1つが nil を返せば通る。oapi-codegen は security を見ても何も生成しないので、ここで仕様と認証をつなぐ
func authenticate(_ context.Context, in *openapi3filter.AuthenticationInput) error {
	ctx := in.RequestValidationInput.Request.Context()
	p, ok := principalFrom(ctx)
	if ok && ((in.SecuritySchemeName == "sessionCookie" && p.via == "session") ||
		(in.SecuritySchemeName == "bearerJWT" && p.via == "jwt")) {
		return nil
	}
	if err, ok := ctx.Value(authErrKey).(error); ok {
		return err
	}
	return errors.New("ログインしていません")
}

// ---- パスワード ----

// dummyHash は、いない名前でログインしようとした時にも bcrypt を1回まわすためのハッシュ。
// まわさないと、「いない名前」の応答が速く返り、どの名前が登録されているかが時間で分かる（ステップ1で測った）
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcryptCost)

func hashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost) // 72バイトを超えると bcrypt.ErrPasswordTooLong
	return string(h), err
}

// checkPassword は、名前とパスワードを照合する。違う理由（名前がない・パスワードが違う）は呼ぶ側に言い分けない
func checkPassword(ctx context.Context, st *store, name, pw string) (oapi.User, bool, error) {
	u, hash, err := st.userByName(ctx, name)
	if errors.Is(err, errNotFound) || (err == nil && hash == "") {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return oapi.User{}, false, nil
	}
	if err != nil {
		return oapi.User{}, false, err
	}
	return u, bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil, nil
}

// ---- ランダムな値（セッション・リフレッシュトークン） ----

// newToken は 32バイト（256ビット）のランダムな値。DB には SHA-256 だけを置く
func newToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // Go 1.24 から crypto/rand.Read は失敗しない
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

func sessionCookieFor(cfg authConfig, value string, maxAge int) string {
	c := &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,                 // JS から読めない（XSS で盗まれない）
		Secure:   cfg.cookieSecure,     // https でだけ送る
		SameSite: http.SameSiteLaxMode, // 別のサイトからの POST には付けない（リンクで来た GET には付く）
	}
	return c.String()
}

// ---- JWT ----

type accessClaims struct {
	Name string `json:"name"`
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// issueAccessToken は、利用者の id・名前・役割を入れて署名する。中身は誰でも読める（暗号化ではなく署名だけ）
func issueAccessToken(cfg authConfig, u oapi.User) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Name: u.Name,
		Role: string(u.Role),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.Id.String(),
			Issuer:    jwtIssuer,
			Audience:  jwt.ClaimStrings{jwtAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(cfg.accessTTL)),
		},
	}).SignedString(cfg.jwtSecret)
}

// parseAccessToken は、署名・方式（HS256 だけ）・発行者・宛先・期限を確かめる。DB は見ない
// （速い代わりに、役割を変えても・ログアウトしても、期限までは中身のまま通る。ステップ2・3で測った）
func parseAccessToken(cfg authConfig, raw string) (principal, error) {
	var c accessClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return cfg.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // "none" や別の方式を受け付けない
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
	return principal{id: id, name: c.Name, role: c.Role, via: "jwt"}, nil
}

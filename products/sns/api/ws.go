package main

// WebSocket の入口と切符（day56 ステップ3）。
// Next.js の Route Handler は Upgrade を受けられないので、ブラウザは edge から Go の /ws へ直につなぐ。ブラウザが持つのは BFF の Cookie だけで、
// Go は Cookie を見ないので、BFF が POST /events/tickets で切符をもらってブラウザに渡し、ブラウザは /ws?ticket=… で開く。
// /ws は仕様（openapi.yaml）に書かず、検証のミドルウェアの外で受ける。HTTP の応答ではなく枠のやりとりで、ヘッダーの Authorization も付けられない
// （ブラウザの WebSocket はヘッダーを足せない）ので、仕様の security では確かめられないため

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"sns-api/internal/shared/caller"
	"sns-api/oapi"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	wsTicketAudience = "sns-ws"
	wsTicketTTL      = 30 * time.Second
)

// wsClaims は、切符の中身。AccessExp は、切符をもらった時のアクセストークンの期限。/ws の接続はそこで閉じる
type wsClaims struct {
	Name      string `json:"name"`
	AccessExp int64  `json:"aexp"`
	jwt.RegisteredClaims
}

func issueWSTicket(cfg authConfig, p principal) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, wsClaims{
		Name: p.name, AccessExp: p.exp.Unix(),
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(), // 1回きりにするための番号（jti）
			Subject:   p.id.String(),
			Issuer:    jwtIssuer,
			Audience:  jwt.ClaimStrings{wsTicketAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(wsTicketTTL)),
		},
	}).SignedString(cfg.jwtSecret)
}

func parseWSTicket(cfg authConfig, raw string) (wsClaims, bool) {
	var c wsClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return cfg.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithAudience(wsTicketAudience),
		jwt.WithExpirationRequired(),
	)
	return c, err == nil && c.ID != ""
}

// usedTickets は、使った切符の jti を期限まで覚える。この台のメモリだけなので、Go を2台にすると、別の台では同じ切符がもう一度通る（day56 ステップ4 で扱う）
type usedTickets struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// use は、初めてなら覚えて true、使用済みなら false
func (u *usedTickets) use(jti string, exp time.Time) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	for k, e := range u.seen { // 期限の過ぎた分を捨てる（30 秒しか持たないので、数は少ない）
		if now.After(e) {
			delete(u.seen, k)
		}
	}
	if _, ok := u.seen[jti]; ok {
		return false
	}
	u.seen[jti] = exp
	return true
}

var wsUsed = &usedTickets{seen: map[string]time.Time{}}

func (s *server) CreateEventTicket(ctx context.Context, _ oapi.CreateEventTicketRequestObject) (oapi.CreateEventTicketResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil || p.viaKey {
		return oapi.CreateEventTicket401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized("ログインしてください")}, nil
	}
	t, err := issueWSTicket(s.cfg, p)
	if err != nil {
		return nil, err
	}
	return oapi.CreateEventTicket201JSONResponse{Ticket: t, ExpiresIn: int(wsTicketTTL.Seconds())}, nil
}

// wsOrigins は、WebSocket を開いてよいページのオリジン（ホスト:ポート）。WEBAUTHN_ORIGINS（画面のオリジン）と同じ
func wsOrigins() []string {
	var out []string
	for _, o := range strings.Split(os.Getenv("WEBAUTHN_ORIGINS"), ",") {
		if u, err := url.Parse(strings.TrimSpace(o)); err == nil && u.Host != "" {
			out = append(out, u.Host)
		}
	}
	return out
}

// wsHandler は、切符を確かめてから、social の WebSocket に渡す
func (s *server) wsHandler() http.Handler {
	origins := wsOrigins()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := parseWSTicket(s.cfg, r.URL.Query().Get("ticket"))
		if !ok {
			writeProblem(w, http.StatusUnauthorized, "切符がないか、期限が過ぎています", nil)
			return
		}
		if !wsUsed.use(c.ID, c.ExpiresAt.Time) {
			writeProblem(w, http.StatusUnauthorized, "この切符は使用済みです", nil)
			return
		}
		id, err := uuid.Parse(c.Subject)
		if err != nil {
			writeProblem(w, http.StatusUnauthorized, "", nil)
			return
		}
		var after *int64
		if a := r.URL.Query().Get("after"); a != "" {
			after = parseAfterParam(a)
		}
		s.ServeWS(w, r, caller.Caller{ID: id, Name: c.Name}, after, time.Unix(c.AccessExp, 0), origins)
	})
}

func parseAfterParam(a string) *int64 {
	var n int64
	for _, ch := range a {
		if ch < '0' || ch > '9' || n > 1e15 {
			return nil
		}
		n = n*10 + int64(ch-'0')
	}
	return &n
}

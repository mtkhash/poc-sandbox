package main

// WebSocket の入口と切符（day56 ステップ3）。
// Next.js の Route Handler は Upgrade を受けられないので、ブラウザは edge から Go の /ws へ直につなぐ。ブラウザが持つのは BFF の Cookie だけで、
// Go は Cookie を見ないので、BFF が POST /events/tickets で切符をもらってブラウザに渡し、ブラウザは /ws?ticket=… で開く。
// /ws は仕様（openapi.yaml）に書かず、検証のミドルウェアの外で受ける。HTTP の応答ではなく枠のやりとりで、ヘッダーの Authorization も付けられない
// （ブラウザの WebSocket はヘッダーを足せない）ので、仕様の security では確かめられないため

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"sns-api/internal/shared/caller"
	"sns-api/oapi"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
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

// ticketStore は、使った切符の jti を期限まで覚える。use は、初めてなら覚えて true、使用済みなら false
type ticketStore interface {
	use(ctx context.Context, jti string, exp time.Time) (bool, error)
}

func newTicketStore(rdb *redis.Client) ticketStore {
	if rdb != nil {
		return redisTickets{rdb}
	}
	return &usedTickets{seen: map[string]time.Time{}}
}

// usedTickets は、この台のメモリだけで覚える。Go を2台にすると、別の台では同じ切符がもう一度通る（day56 ステップ4 で確かめた）
type usedTickets struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (u *usedTickets) use(_ context.Context, jti string, exp time.Time) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	for k, e := range u.seen { // 期限の過ぎた分を捨てる（30 秒しか持たないので、数は少ない）
		if now.After(e) {
			delete(u.seen, k)
		}
	}
	if _, ok := u.seen[jti]; ok {
		return false, nil
	}
	u.seen[jti] = exp
	return true, nil
}

// redisTickets は、全台で同じ Redis に覚える（day56 ステップ4）。SET NX で、先に置いた1台だけが通る。
// Redis に聞けない時は断る（閉じる側に倒す）。通すと、止まっている間は切符が何度でも使え、1回きりの約束が崩れる。
// 断っても、ブラウザは SSE（/api/events）で知らせを受けられ、WebSocket は張り直しで戻る
type redisTickets struct{ rdb *redis.Client }

func (r redisTickets) use(ctx context.Context, jti string, exp time.Time) (bool, error) {
	ttl := time.Until(exp)
	if ttl <= 0 {
		return false, nil
	}
	return r.rdb.SetNX(ctx, "sns:ticket:"+jti, 1, ttl+time.Second).Result()
}

// newNoticeRedis は、url が空なら nil。止まっている時に、いいねや切符の確かめを長く待たせないよう、つなぐ・読み書きを timeout で縛る（day34 の回数のバケツと同じ）
func newNoticeRedis(url string, timeout time.Duration) (*redis.Client, error) {
	if url == "" {
		return nil, nil
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout = timeout, timeout, timeout
	opt.MaxRetries = -1
	return redis.NewClient(opt), nil
}

// originAllowed は、ページのオリジンが画面のものか（coder/websocket の Accept と同じ決まり: Origin なし・Host と同じ・patterns に合う）。
// 切符を使用済みにする前に見る。Accept に任せると、別のオリジンで断った切符まで使用済みになった（day56 ステップ3 で見つけ、ステップ4 で直した）
func originAllowed(r *http.Request, patterns []string) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	for _, p := range patterns {
		if ok, _ := path.Match(strings.ToLower(p), strings.ToLower(u.Host)); ok {
			return true
		}
	}
	return false
}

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
		if !originAllowed(r, origins) {
			writeProblem(w, http.StatusForbidden, "このページからは開けません", nil)
			return
		}
		ok, err := s.tickets.use(r.Context(), c.ID, c.ExpiresAt.Time)
		if err != nil {
			slog.WarnContext(r.Context(), "切符を確かめられません", "err", err)
			writeProblem(w, http.StatusServiceUnavailable, "切符を確かめられません", nil)
			return
		}
		if !ok {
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

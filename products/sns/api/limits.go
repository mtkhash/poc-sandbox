package main

// 外に出すと要る上限（day27 ステップ3）。本文の大きさ（両方の入口）と、API キーごとの回数（/v1 だけ）

import (
	"fmt"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// maxBody は、本文の上限。いちばん大きい正しい本文（投稿の280文字は UTF-8 で最大 1120バイト）の10倍ほど。
// 上限がないと、検証は本文を最後まで読んでから「280文字を超えています」と断るので、100MB で Go のメモリが 595MiB になった
const maxBody = 16 << 10

// limitBody は、Content-Length が上限を超えていれば読まずに 413。分からない時（chunked）は、読みながら上限で止める。
// 読みながら止めた時は、検証（kin-openapi）が「読めなかった」として返すので、validationErrorHandler で 413 にする
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > maxBody {
			writeProblem(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("本文は %d バイトまでです", maxBody), nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

// ---- 回数の制限（トークンバケット） ----

// keyLimiter は、API キーごとのバケツ。バケツには最大 burst 個のトークンがあり、毎秒 perSec 個ずつ溜まる。
// 1リクエストで1個使い、空なら 429。続けて呼ぶと burst 回までは通り、その後は perSec 回/秒に均される。
// バケツは Go のメモリにあるので、Go を複数台にすると台ごとに数える（ステップ3で確かめる）
type keyLimiter struct {
	perSec float64
	burst  int
	mu     sync.Mutex
	keys   map[uuid.UUID]*keyBucket
}

type keyBucket struct {
	lim  *rate.Limiter
	seen time.Time
}

func newKeyLimiter(perSec float64, burst int) *keyLimiter {
	l := &keyLimiter{perSec: perSec, burst: burst, keys: map[uuid.UUID]*keyBucket{}}
	go l.sweep()
	return l
}

func (l *keyLimiter) bucket(id uuid.UUID) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.keys[id]
	if !ok {
		b = &keyBucket{lim: rate.NewLimiter(rate.Limit(l.perSec), l.burst)}
		l.keys[id] = b
	}
	b.seen = time.Now()
	return b.lim
}

// sweep は、満タンに戻るより長く使われていないバケツを捨てる（作り直しても満タンなので同じ）
func (l *keyLimiter) sweep() {
	full := time.Duration(float64(l.burst)/l.perSec*float64(time.Second)) + time.Minute
	for range time.Tick(time.Minute) {
		l.mu.Lock()
		for id, b := range l.keys {
			if time.Since(b.seen) > full {
				delete(l.keys, id)
			}
		}
		l.mu.Unlock()
	}
}

// middleware は、identify の後（キーが分かってから）、検証の前に置く。キーのないリクエストは検証が 401 で断るので数えない。
// ヘッダーは IETF の RateLimit ヘッダーの草案の形（q = バケツの大きさ、w = 空から満タンまでの秒、r = 残り、t = 満タンまでの秒）
func (l *keyLimiter) middleware(next http.Handler) http.Handler {
	window := int(math.Ceil(float64(l.burst) / l.perSec))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := principalFrom(r.Context())
		if !ok || !p.viaKey {
			next.ServeHTTP(w, r)
			return
		}
		lim := l.bucket(p.keyID)
		now := time.Now()
		res := lim.ReserveN(now, 1)
		wait := res.DelayFrom(now)
		if wait > 0 {
			res.CancelAt(now) // 待って通すのではなく断る。予約を戻さないと、断ったリクエストの分までトークンが減る
		}
		tokens := lim.TokensAt(now)
		toFull := int(math.Ceil((float64(l.burst) - math.Max(tokens, 0)) / l.perSec))
		w.Header().Set("RateLimit-Policy", fmt.Sprintf(`"key";q=%d;w=%d`, l.burst, window))
		w.Header().Set("RateLimit", fmt.Sprintf(`"key";r=%d;t=%d`, int(math.Max(math.Floor(tokens), 0)), toFull))
		if wait > 0 {
			w.Header().Set("Retry-After", fmt.Sprint(int(math.Ceil(wait.Seconds()))))
			writeProblem(w, http.StatusTooManyRequests, "回数の上限を超えました。Retry-After の秒数だけ待ってください", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

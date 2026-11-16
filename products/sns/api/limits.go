package main

// 外に出すと要る上限（day27 ステップ3）。本文の大きさ（両方の入口）と、API キーごとの回数（/v1 だけ）。
// ログインの試行の回数（day31 ステップ2）

import (
	"context"
	"crypto/subtle"
	"fmt"
	"math"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// maxBody は、本文の上限。いちばん大きい正しい本文（投稿の280文字は UTF-8 で最大 1120バイト）の10倍ほど。
// 上限がないと、検証は本文を最後まで読んでから「280文字を超えています」と断るので、100MB で Go のメモリが 595MiB になった
// 実験用（day59 ステップ6）。LAB_MAX_BODY（バイト）で替える。同じ上限を edge・web・Go のどこで断るかを比べる
var maxBody = int64(floatEnv("LAB_MAX_BODY", 16<<10))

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

// buckets は、キーごとのバケツ。バケツには最大 burst 個のトークンがあり、毎秒 perSec 個ずつ溜まる。
// 1回で1個使い、空なら断る。続けて呼ぶと burst 回までは通り、その後は perSec 回/秒に均される。
// バケツは Go のメモリにあるので、Go を複数台にすると台ごとに数える（day27 ステップ3で確かめる）
type buckets[K comparable] struct {
	perSec float64
	burst  int
	mu     sync.Mutex
	keys   map[K]*keyBucket
}

type keyBucket struct {
	lim  *rate.Limiter
	seen time.Time
}

func newBuckets[K comparable](perSec float64, burst int) *buckets[K] {
	b := &buckets[K]{perSec: perSec, burst: burst, keys: map[K]*keyBucket{}}
	go b.sweep()
	return b
}

func (l *buckets[K]) bucket(k K) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.keys[k]
	if !ok {
		b = &keyBucket{lim: rate.NewLimiter(rate.Limit(l.perSec), l.burst)}
		l.keys[k] = b
	}
	b.seen = time.Now()
	return b.lim
}

// sweep は、満タンに戻るより長く使われていないバケツを捨てる（作り直しても満タンなので同じ）
func (l *buckets[K]) sweep() {
	full := time.Duration(float64(l.burst)/l.perSec*float64(time.Second)) + time.Minute
	for range time.Tick(time.Minute) {
		l.mu.Lock()
		for k, b := range l.keys {
			if time.Since(b.seen) > full {
				delete(l.keys, k)
			}
		}
		l.mu.Unlock()
	}
}

// keyLimiter は、API キーごとのバケツ（day27 ステップ3）
type keyLimiter struct {
	*buckets[uuid.UUID]
	rs   *redisBuckets // nil ならメモリのバケツ（day34 ステップ3）
	fail failMode
}

func newKeyLimiter(perSec float64, burst int, rs *redisBuckets, fail failMode) *keyLimiter {
	return &keyLimiter{newBuckets[uuid.UUID](perSec, burst), rs, fail}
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
		var wait time.Duration
		var tokens float64
		viaRedis := l.rs != nil
		if viaRedis {
			var err error
			wait, tokens, err = l.rs.take(r.Context(), spec{"rl:key:" + p.keyID.String(), l.perSec, l.burst})
			if err != nil {
				logRedisErr("key", err, l.fail)
				switch l.fail {
				case "open":
					next.ServeHTTP(w, r)
					return
				case "closed":
					writeRateStoreDown(w)
					return
				}
				viaRedis = false // local: この台のメモリで数える
			}
		}
		if !viaRedis {
			lim := l.bucket(p.keyID)
			now := time.Now()
			res := lim.ReserveN(now, 1)
			wait = res.DelayFrom(now)
			if wait > 0 {
				res.CancelAt(now) // 待って通すのではなく断る。予約を戻さないと、断ったリクエストの分までトークンが減る
			}
			tokens = lim.TokensAt(now)
		}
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

// ---- ログインの試行の回数（day31 ステップ2） ----

// loginLimiter は、ログインの試行を IP ごと・名前ごとに数える。bcrypt の前に断るので、総当たりで CPU を使い切られることも防ぐ。
//
//	IP ごと   … 1つの IP から、多くの名前やパスワードを試すのを止める
//	名前ごと … 多くの IP から、1人に試すのを止める
//
// いない名前も同じに数える（429 になるかどうかで、登録の有無が分からないように）。
// 成功も失敗も、試す前に1つ使う（失敗だけを後で数えると、同時に送った分は、数える前に全部 bcrypt まで届く）
type loginLimiter struct {
	ip, name *buckets[string]
	kind     string        // Redis のキーの頭（login・mail）。同じ名前でも種類ごとに別のバケツ
	rs       *redisBuckets // nil ならメモリのバケツ（day34 ステップ3）
	fail     failMode
}

func newLoginLimiter(kind string, ipEvery time.Duration, ipBurst int, nameEvery time.Duration, nameBurst int, rs *redisBuckets, fail failMode) *loginLimiter {
	return &loginLimiter{
		ip:   newBuckets[string](1/ipEvery.Seconds(), ipBurst),
		name: newBuckets[string](1/nameEvery.Seconds(), nameBurst),
		kind: kind, rs: rs, fail: fail,
	}
}

// allow は、試してよければ 0、だめなら次に試せるまでの時間を返す。断った方のバケツは減らさない。
// trusted（前にこの端末で成功した印がある）なら、名前ごとのバケツは見ない。IP ごとは見る
func (l *loginLimiter) allow(ctx context.Context, name, ip string, trusted bool) (time.Duration, error) {
	if l.rs != nil {
		specs := []spec{{"rl:" + l.kind + ":ip:" + ip, l.ip.perSec, l.ip.burst}}
		if !trusted {
			specs = append(specs, spec{"rl:" + l.kind + ":name:" + name, l.name.perSec, l.name.burst})
		}
		wait, _, err := l.rs.take(ctx, specs...)
		if err == nil {
			return wait, nil
		}
		logRedisErr(l.kind, err, l.fail)
		switch l.fail {
		case "open":
			return 0, nil
		case "closed":
			return 0, errRateStore
		}
		// local: この台のメモリで数える
	}
	now := time.Now()
	var wait time.Duration
	lims := []*rate.Limiter{l.ip.bucket(ip)}
	if !trusted {
		lims = append(lims, l.name.bucket(name))
	}
	for _, lim := range lims {
		res := lim.ReserveN(now, 1)
		if d := res.DelayFrom(now); d > 0 {
			res.CancelAt(now)
			wait = max(wait, d)
		}
	}
	return wait, nil
}

// ---- 相手の IP ----

const clientIPKey ctxKey = principalKey + 2

// withClientIP は、相手の IP をリクエストに付ける（ハンドラーは http.Request を受け取らないので、ctx で渡す）。
// BFF を通ると接続の相手は BFF なので、BFF が利用者の IP を X-Client-IP で伝える。信じるのは X-Proxy-Secret が secret と合う時だけ。
// 名乗っただけの IP を信じると、毎回違う IP を名乗って IP ごとの制限をすり抜けられる。ネットワークの範囲（172.23.0.0/16）でも信じない。
// ホストから 8101 への直の接続も、Docker の出入り口の 172.23.0.1 に見えるため（day31 ステップ2）
func withClientIP(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if secret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Proxy-Secret")), []byte(secret)) == 1 {
			if c := net.ParseIP(r.Header.Get("X-Client-IP")); c != nil {
				ip = c.String()
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIPKey, ip)))
	})
}

func clientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey).(string)
	return ip
}

// writeRateStoreDown は、closed の時に回数を数える所へ届かなかったことを 503 で返す。Retry-After は目安
func writeRateStoreDown(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	writeProblem(w, http.StatusServiceUnavailable, "回数を数える所に届きません。少し待ってからやり直してください", nil)
}

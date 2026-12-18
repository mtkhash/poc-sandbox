package main

import (
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

// genCache は、トークンの世代（day32 ステップ4）を台のメモリに覚える（day64 ステップ4）。
// 世代の確認は毎リクエスト primary を1回引くので、primary が落ちるとログイン済みの読み取りまで止まった（day64 ステップ2）。
//   - ttl: 覚えてからこの間は DB を引かない。代わりに、ほかの台で世代を進めても、この台では最大 ttl の間は古いトークンが通る
//   - stale: DB に聞けなかった時、読み取り（GET・HEAD）に限り、覚えてからこの間は最後に知っていた世代で判定する。
//     止めたはずのトークンでも、障害の間は読み取りに通る。day34 の RATE_FAIL=local と同じく、守りの精度を落としても使えなくはしない
//
// どちらも 0 なら作らない（今までどおり毎回 DB）
type genCache struct {
	ttl, stale time.Duration
	now        func() time.Time

	mu sync.Mutex
	m  map[uuid.UUID]genEntry
}

type genEntry struct {
	gen int
	at  time.Time // DB から引いた時刻
}

func newGenCache(ttl, stale time.Duration) *genCache {
	if ttl <= 0 && stale <= 0 {
		return nil
	}
	return &genCache{ttl: ttl, stale: stale, now: time.Now, m: map[uuid.UUID]genEntry{}}
}

// fresh は、ttl の内に覚えた世代があれば返す
func (c *genCache) fresh(id uuid.UUID) (int, bool) {
	if c == nil || c.ttl <= 0 {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[id]
	if !ok || c.now().Sub(e.at) >= c.ttl {
		return 0, false
	}
	return e.gen, true
}

// fallback は、DB に聞けなかった時に使う世代。stale の内に覚えたものだけ。経った秒も返す（ログ用）
func (c *genCache) fallback(id uuid.UUID) (int, time.Duration, bool) {
	if c == nil || c.stale <= 0 {
		return 0, 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[id]
	if !ok {
		return 0, 0, false
	}
	age := c.now().Sub(e.at)
	if age >= c.stale {
		return 0, 0, false
	}
	return e.gen, age, true
}

func (c *genCache) put(id uuid.UUID, gen int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// 使われなくなった人で増え続けないよう、大きくなったら丸ごと捨てる（覚えは DB の写しなので、捨てても引き直すだけ）
	if len(c.m) >= 100000 {
		c.m = map[uuid.UUID]genEntry{}
	}
	c.m[id] = genEntry{gen: gen, at: c.now()}
}

func (c *genCache) forget(id uuid.UUID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, id)
}

// clear は、この台で誰かの世代を進めた時に、覚えを全部捨てる。進めるのはリセット・退会などのまれな操作で、
// どの人の世代かは本文のトークンからしか分からない（リセットはログインせずに来る）ので、人を選ばずに捨てる
func (c *genCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = map[uuid.UUID]genEntry{}
}

// bumpsGeneration は、成功すると誰かの世代を進める操作（day32・day60）。パスは /v1・/v2 の頭を外した後の形
func bumpsGeneration(method, path string) bool {
	switch method + " " + path {
	case "POST /password-resets/confirm", // パスワードのリセット
		"POST /me/totp/confirm",    // 2段目を有効にする（day60 ステップ6）
		"POST /backchannel-logout", // Google からのログアウト（day60 ステップ5）
		"DELETE /me":               // 退会（day60）
		return true
	}
	return false
}

// statusRecorder は、応答の状態だけを覚える。世代を進める操作（GET でない・SSE でない）にだけ使う
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

package main

// 回数のバケツを Redis に寄せる（day34 ステップ3）。
// Go を複数台にすると、メモリのバケツは台ごとに別になり、通る回数が台の数だけ増える（day27・day34 ステップ2）。
// RATE_REDIS_URL があれば、どの台も同じ Redis のバケツを使う。空ならこれまでどおり各台のメモリ。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// takeScript は、いくつかのバケツを一度に確かめ、全部に空きがある時だけ全部から1つずつ減らす（断った方のバケツは減らさない、をメモリ版と同じにする）。
// 時計は Redis の TIME を使う。台ごとの時計のずれで、満タンに戻る時刻が台によって違わないように。
// KEYS[i] のバケツの1秒あたりの戻り・大きさは ARGV[2i-1]・ARGV[2i]。返すのは {待つミリ秒（通すなら 0）, 先頭のバケツの残り×1000}
var takeScript = redis.NewScript(`
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
local n = #KEYS
local tok = {}
local wait = 0
for i = 1, n do
  local rate = tonumber(ARGV[2 * i - 1])
  local burst = tonumber(ARGV[2 * i])
  local h = redis.call('HMGET', KEYS[i], 'tok', 'ts')
  local cur = tonumber(h[1])
  local ts = tonumber(h[2])
  if cur == nil then cur = burst; ts = now end
  cur = math.min(burst, cur + (now - ts) / 1000 * rate)
  tok[i] = cur
  if cur < 1 then wait = math.max(wait, math.ceil((1 - cur) / rate * 1000)) end
end
for i = 1, n do
  local rate = tonumber(ARGV[2 * i - 1])
  local burst = tonumber(ARGV[2 * i])
  if wait == 0 then tok[i] = tok[i] - 1 end
  redis.call('HSET', KEYS[i], 'tok', tok[i], 'ts', now)
  redis.call('PEXPIRE', KEYS[i], math.ceil(burst / rate * 1000) + 60000)
end
return {wait, math.floor(tok[1] * 1000)}
`)

type redisBuckets struct {
	rdb     *redis.Client
	timeout time.Duration
	// 失敗したら、この時間は Redis に聞かない（ブレーカー）。止まっている間、リクエストごとに timeout を待たないため。
	// 0 なら毎回聞く。戻ったことに気づくのは最大でこの時間だけ遅れる
	breakFor  time.Duration
	downUntil atomic.Int64 // UnixNano。この時刻まで聞かない
}

// newRedisBuckets は、url が空なら nil（メモリ版を使う）。つながるかは最初の1回では確かめない（Redis が後から起きても動くように）
func newRedisBuckets(url string, timeout, breakFor time.Duration) (*redisBuckets, error) {
	if url == "" {
		return nil, nil
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	// 止まっている時に、リクエストごとに長く待たない。つなぐのも読み書きも同じ上限
	opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout = timeout, timeout, timeout
	opt.MaxRetries = -1
	return &redisBuckets{rdb: redis.NewClient(opt), timeout: timeout, breakFor: breakFor}, nil
}

// spec は、1つのバケツ。key は Redis のキー
type spec struct {
	key    string
	perSec float64
	burst  int
}

// take は、全部に空きがあれば全部から1つ減らして 0 を返す。なければ、次に全部通るまでの待ちを返し、何も減らさない。
// left は先頭のバケツの残り。err は Redis に聞けなかった時
func (r *redisBuckets) take(ctx context.Context, specs ...spec) (wait time.Duration, left float64, err error) {
	if time.Now().UnixNano() < r.downUntil.Load() {
		return 0, 0, errRedisBroken
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	keys := make([]string, len(specs))
	args := make([]any, 0, 2*len(specs))
	for i, s := range specs {
		keys[i] = s.key
		args = append(args, strconv.FormatFloat(s.perSec, 'f', -1, 64), s.burst)
	}
	res, err := takeScript.Run(ctx, r.rdb, keys, args...).Int64Slice()
	if err != nil {
		if r.breakFor > 0 {
			r.downUntil.Store(time.Now().Add(r.breakFor).UnixNano())
		}
		return 0, 0, err
	}
	return time.Duration(res[0]) * time.Millisecond, float64(res[1]) / 1000, nil
}

// failMode は、Redis に聞けなかった時にどうするか（day34 ステップ4）。
//
//	open   … 数えずに通す（使えることを取る。止まっている間は上限がない）
//	closed … 断る（守りを取る。止まっている間はログインもできない）
//	local  … その台のメモリのバケツで数える（止まっている間は台の数だけ増えるが、上限はある）
type failMode string

// errRateStore は、回数を数える所に届かなかったこと。closed の時に返し、503 にする
var errRateStore = errors.New("rate store unavailable")

// errRedisBroken は、ブレーカーが開いていて、Redis に聞かずに断ったこと
var errRedisBroken = errors.New("redis skipped (breaker open)")

func logRedisErr(kind string, err error, mode failMode) {
	if errors.Is(err, errRedisBroken) {
		return // ブレーカーが開いている間は、リクエストごとには書かない（最初の失敗で1回書いた）
	}
	slog.Warn("回数のバケツ（Redis）に聞けません", "kind", kind, "err", err, "mode", string(mode))
}

func parseFailMode(s string) (failMode, error) {
	switch m := failMode(s); m {
	case "open", "closed", "local":
		return m, nil
	case "":
		return "local", nil
	}
	return "", fmt.Errorf("RATE_FAIL は open・closed・local のどれか: %q", s)
}
